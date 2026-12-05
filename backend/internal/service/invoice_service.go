package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/invoice"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

type InvoiceService struct {
	db       *sql.DB
	config   InvoiceRuntimeConfigProvider
	upstream InvoiceUpstream
	cache    *BillingCacheService
	auth     APIKeyAuthCacheInvalidator
}

func NewInvoiceService(db *sql.DB, cfg InvoiceRuntimeConfigProvider, upstream InvoiceUpstream, cache *BillingCacheService, auth APIKeyAuthCacheInvalidator) *InvoiceService {
	return &InvoiceService{db: db, config: cfg, upstream: upstream, cache: cache, auth: auth}
}

func (s *InvoiceService) userBalance(ctx context.Context, q invoiceQuery, userID int64, lock bool) (invoiceBalance, error) {
	if userID <= 0 {
		return invoiceBalance{}, ErrInvoiceDisabled
	}
	balance, err := invoiceUserBalance(ctx, q, userID, lock)
	if err == nil && balance.Subsite {
		err = ErrInvoiceDisabled
	}
	return balance, err
}

func (s *InvoiceService) invoiceConfigForUser(ctx context.Context, userID int64) (InvoiceConfig, error) {
	cfg, err := s.config.Load(ctx)
	if err == nil && userID > 0 && !cfg.Enabled {
		err = ErrInvoiceDisabled
	}
	return cfg, err
}

func (s *InvoiceService) enabledOptions(ctx context.Context, userID int64) (InvoiceConfig, *invoice.OptionsResponse, error) {
	cfg, err := s.invoiceConfigForUser(ctx, userID)
	if err != nil {
		return cfg, nil, err
	}
	opts, err := s.config.ProviderOptions(ctx, cfg)
	return cfg, opts, err
}

func (s *InvoiceService) invoiceConfigInTx(ctx context.Context, tx *sql.Tx) (InvoiceConfig, error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, InvoiceConfigLockID); err != nil {
		return InvoiceConfig{}, err
	}
	return s.config.LoadInTx(ctx, tx)
}

func (s *InvoiceService) GetOptions(ctx context.Context, userID int64) (*InvoiceUserOptions, error) {
	balance, err := s.userBalance(ctx, s.db, userID, false)
	if err != nil {
		return nil, err
	}
	cfg, options, err := s.enabledOptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := &InvoiceUserOptions{
		Enabled: true, Protocol: invoiceProtocol(cfg.BaseURL), Products: []InvoiceUserProduct{},
		AgreementVersion: InvoiceAgreementVersion,
		UserRates:        make(map[string]InvoiceDecimal),
		TaxRates:         make(map[string][]string), ProcessingDays: publicInvoiceOptionLabel(options.ProcessingDays), AIEnabled: options.AIEnabled,
		CNYToBalanceRate: InvoiceDecimal{cfg.CNYToBalanceRate},
		DefaultItem:      cfg.DefaultItem, MinAmountCNY: InvoiceDecimal{cfg.MinAmountCNY},
		UserBalance: InvoiceDecimal{balance.Available.Add(balance.Frozen)}, AvailableBalance: InvoiceDecimal{balance.Available},
		UnsettledBalance: InvoiceDecimal{balance.Frozen},
	}
	if result.Protocol == "open_v1" {
		surchargeBps := cfg.SurchargePercent.Shift(2).IntPart()
		for _, product := range options.Products {
			result.Products = append(result.Products, InvoiceUserProduct{
				InvoiceOptionID: product.ID, Label: publicInvoiceOptionLabel(product.Label), CompanyNameRequired: product.CompanyNameRequired,
				InvoiceCategory: strings.ToLower(product.InvoiceCategory), CategoryName: publicInvoiceOptionLabel(product.CategoryName),
				TaxRateBps: int64(product.TaxRateBps), UserFeeRateBps: int64(product.CustomerFeeRateBps) + surchargeBps,
				MinAmountCent: product.MinAmountCent, MaxAmountCent: product.MaxAmountCent,
				AllowedInvoiceItems:    append([]string{}, product.AllowedInvoiceItems...),
				AllowCustomInvoiceItem: product.AllowCustomInvoiceItem, IssuanceTiming: publicInvoiceOptionLabel(product.IssuanceTiming),
			})
		}
		return result, nil
	}
	for combination, rates := range options.TaxRates {
		for _, key := range rates {
			rate, ok := options.Rates[key]
			if !ok || !validInvoiceRate(rate) {
				continue
			}
			result.TaxRates[combination] = append(result.TaxRates[combination], key)
			result.UserRates[key] = InvoiceDecimal{rate.Add(cfg.SurchargePercent)}
		}
	}
	return result, nil
}

func (s *InvoiceService) Availability(ctx context.Context, userID int64) (bool, error) {
	if _, err := s.userBalance(ctx, s.db, userID, false); err != nil {
		if errors.Is(err, ErrInvoiceDisabled) {
			return false, nil
		}
		return false, err
	}
	cfg, err := s.config.Load(ctx)
	return cfg.Enabled, err
}

func (s *InvoiceService) Eligibility(ctx context.Context, userID int64, rawIDs []int64) (map[int64]InvoiceOrderEligibility, error) {
	if _, err := s.userBalance(ctx, s.db, userID, false); err != nil {
		return nil, err
	}
	if _, err := s.invoiceConfigForUser(ctx, userID); err != nil {
		return nil, err
	}
	ids, err := normalizeInvoiceOrderIDs(rawIDs)
	if err != nil {
		return nil, err
	}
	orders, err := invoicePaymentOrders(ctx, s.db, userID, ids, false)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]InvoiceOrderEligibility, len(orders))
	for _, order := range orders {
		result[order.ID] = InvoiceOrderEligibility{Eligible: order.Eligible && order.Active == nil, Invoice: order.Active}
	}
	return result, nil
}

func normalizeInvoiceOrderIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 || len(ids) > InvoiceMaxOrders {
		return nil, infraerrors.BadRequest("INVOICE_ORDER_LIMIT", "select between 1 and 100 payment orders")
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	if sorted[0] <= 0 {
		return nil, ErrInvoiceInvalidOrder
	}
	return slices.Compact(sorted), nil
}

func validInvoiceRate(rate decimal.Decimal) bool {
	return rate.Exponent() >= -8 && rate.Exponent() <= 2 && !rate.IsNegative() &&
		rate.LessThanOrEqual(decimal.NewFromInt(100)) && rate.Equal(rate.Round(2))
}

func invoiceSelection(options *invoice.OptionsResponse, category, seller, taxRate string) (decimal.Decimal, error) {
	rate, ok := options.Rates[taxRate]
	allowed := category == "normal" || category == "special"
	if !allowed || !ok || !validInvoiceRate(rate) || !slices.Contains(options.TaxRates[seller+"_"+category], taxRate) {
		return decimal.Zero, infraerrors.BadRequest("INVOICE_INVALID_TAX_SELECTION", "select an invoice category, seller and tax rate offered by the provider")
	}
	return rate, nil
}

type invoiceQuoteSelection struct {
	product      *invoice.ProductOption
	item         string
	upstreamRate decimal.Decimal
}

func resolveInvoiceQuote(cfg InvoiceConfig, options *invoice.OptionsResponse, optionID, item, category, seller, taxRate string) (invoiceQuoteSelection, error) {
	var result invoiceQuoteSelection
	if invoice.IsOpenV1(cfg.BaseURL) {
		if optionID != "" {
			for _, product := range options.Products {
				if product.ID == optionID {
					selectedItem, err := resolveInvoiceProductItem(product, cfg.DefaultItem, item)
					return invoiceQuoteSelection{&product, selectedItem, decimal.New(int64(product.CustomerFeeRateBps), -2)}, err
				}
			}
		}
		return result, infraerrors.BadRequest("INVOICE_INVALID_PRODUCT", "select an available invoice product")
	}
	if optionID != "" {
		return result, infraerrors.Conflict("INVOICE_OPTIONS_CHANGED", "invoice configuration has changed; preview the fee again")
	}
	rate, err := invoiceSelection(options, category, seller, taxRate)
	if item == "" {
		item = cfg.DefaultItem
	}
	return invoiceQuoteSelection{item: item, upstreamRate: rate}, err
}

func resolveInvoiceProductItem(product invoice.ProductOption, defaultItem, requested string) (string, error) {
	item, err := invoiceText(requested, 255)
	if err != nil {
		return "", err
	}
	if item == "" {
		switch {
		case slices.Contains(product.AllowedInvoiceItems, defaultItem):
			item = defaultItem
		case len(product.AllowedInvoiceItems) > 0:
			item = product.AllowedInvoiceItems[0]
		case product.AllowCustomInvoiceItem:
			item = defaultItem
		}
	}
	if item == "" || (!product.AllowCustomInvoiceItem && !slices.Contains(product.AllowedInvoiceItems, item)) {
		return "", infraerrors.BadRequest("INVOICE_INVALID_ITEM", "select an invoice item allowed by the invoice product")
	}
	return invoiceText(item, 255)
}

func (selection invoiceQuoteSelection) checkAmount(amount decimal.Decimal) error {
	if selection.product == nil {
		return nil
	}
	cent := amount.Shift(2)
	if !cent.IsPositive() || !cent.IsInteger() || cent.GreaterThan(decimal.NewFromInt(invoice.MaxOpenV1AmountCent)) {
		return infraerrors.BadRequest("INVOICE_INVALID_AMOUNT", "the invoice amount must be representable in whole cents")
	}
	for _, bound := range []struct {
		value   string
		outside func(decimal.Decimal) bool
		failure error
	}{
		{selection.product.MinAmountCent, cent.LessThan, infraerrors.BadRequest("INVOICE_AMOUNT_BELOW_MINIMUM", "the invoice amount is below the product minimum")},
		{selection.product.MaxAmountCent, cent.GreaterThan, infraerrors.BadRequest("INVOICE_AMOUNT_ABOVE_MAXIMUM", "the invoice amount exceeds the product maximum")},
	} {
		if bound.value == "" {
			continue
		}
		limit, err := strconv.ParseInt(bound.value, 10, 64)
		if err != nil || limit < 0 {
			return errInvoiceProvider
		}
		if bound.outside(decimal.NewFromInt(limit)) {
			return bound.failure
		}
	}
	return nil
}

func invoiceQuoteFingerprint(cfg InvoiceConfig, ids []int64, selection invoiceQuoteSelection, fee InvoiceFeeCalculation) (string, error) {
	data, err := json.Marshal(struct {
		BaseURL         string
		AccountScope    string
		OptionsRevision [sha256.Size]byte
		IDs             []int64
		Product         *invoice.ProductOption
		Item            string
		Fee             InvoiceFeeCalculation
	}{cfg.BaseURL, cfg.AccountScope, cfg.optionsRevision, ids, selection.product, selection.item, fee})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func invoiceText(text string, maxRunes int) (string, error) {
	text = strings.TrimSpace(text)
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxRunes ||
		strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return "", infraerrors.BadRequest("INVOICE_INVALID_TEXT", "invoice text contains unsupported characters or exceeds its length limit")
	}
	return text, nil
}

func computeInvoiceFee(orders []invoiceEligibleOrder, cfg InvoiceConfig, upstreamRate decimal.Decimal) (InvoiceFeeCalculation, error) {
	var paid, credited, balanceOrderPaid decimal.Decimal
	for _, order := range orders {
		paid = paid.Add(order.Paid)
		if order.OrderType == payment.OrderTypeBalance {
			credited = credited.Add(order.Credited)
			balanceOrderPaid = balanceOrderPaid.Add(order.Paid)
		}
	}
	if paid.LessThan(cfg.MinAmountCNY) {
		return InvoiceFeeCalculation{}, infraerrors.BadRequest("INVOICE_AMOUNT_BELOW_MINIMUM", "the invoice amount is below the configured minimum")
	}
	rate := upstreamRate.Add(cfg.SurchargePercent)
	fee := paid.Mul(rate).Shift(-2).Round(2)
	ratio := cfg.CNYToBalanceRate
	var balanceFee decimal.Decimal
	hasOverride := ratio.IsPositive()
	if hasOverride {
		balanceFee = fee.Mul(ratio).Round(8)
	} else {
		if !balanceOrderPaid.IsPositive() || !credited.IsPositive() {
			return InvoiceFeeCalculation{}, ErrInvoiceInvalidOrderRatio
		}
		ratio = credited.DivRound(balanceOrderPaid, 8)
		balanceFee = fee.Mul(credited).DivRound(balanceOrderPaid, 8)
	}
	if !ratio.IsPositive() {
		return InvoiceFeeCalculation{}, ErrInvoiceInvalidOrderRatio
	}
	return InvoiceFeeCalculation{
		OrderCount: len(orders), InvoiceAmountCNY: InvoiceDecimal{paid}, CreditedAmountTotal: InvoiceDecimal{credited},
		UpstreamFeeRate: InvoiceDecimal{upstreamRate}, SurchargeFeeRate: InvoiceDecimal{cfg.SurchargePercent},
		UserFeeRate: InvoiceDecimal{rate}, CNYToBalanceRate: InvoiceDecimal{ratio}, FeeAmountCNY: InvoiceDecimal{fee},
		FeeBalanceAmount: InvoiceDecimal{balanceFee}, UsedOverrideRate: hasOverride,
	}, nil
}

func invoiceQuoteOrders(ctx context.Context, q invoiceQuery, userID int64, ids []int64, lock bool) ([]invoiceEligibleOrder, error) {
	orders, err := invoicePaymentOrders(ctx, q, userID, ids, lock)
	if err != nil {
		return nil, err
	}
	if len(orders) != len(ids) {
		return nil, ErrInvoiceInvalidOrder
	}
	for _, order := range orders {
		if order.Active != nil {
			return nil, ErrInvoiceOrderOccupied
		}
		if !order.Eligible {
			return nil, ErrInvoiceInvalidOrder
		}
	}
	return orders, nil
}

func (s *InvoiceService) Preview(ctx context.Context, userID int64, input InvoicePreviewInput) (*InvoicePreview, error) {
	if len(input.RedeemCodeIDs) > 0 {
		return nil, ErrInvoiceInvalidOrder
	}
	ids, err := normalizeInvoiceOrderIDs(input.PaymentOrderIDs)
	if err != nil {
		return nil, err
	}
	balance, err := s.userBalance(ctx, s.db, userID, false)
	if err != nil {
		return nil, err
	}
	cfg, opts, err := s.enabledOptions(ctx, userID)
	if err != nil {
		return nil, err
	}
	selection, err := resolveInvoiceQuote(cfg, opts, strings.TrimSpace(input.InvoiceOptionID), input.ItemName,
		strings.ToLower(strings.TrimSpace(input.Category)), strings.ToLower(strings.TrimSpace(input.Seller)),
		strings.ToUpper(strings.TrimSpace(input.TaxRate)))
	if err != nil {
		return nil, err
	}
	orders, err := invoiceQuoteOrders(ctx, s.db, userID, ids, false)
	if err != nil {
		return nil, err
	}
	breakdown, err := computeInvoiceFee(orders, cfg, selection.upstreamRate)
	if err != nil {
		return nil, err
	}
	if err := selection.checkAmount(breakdown.InvoiceAmountCNY.Decimal); err != nil {
		return nil, err
	}
	remaining := balance.Available.Sub(breakdown.FeeBalanceAmount.Decimal)
	preview := &InvoicePreview{
		InvoiceUserFeeCalculation: breakdown.userFee(), UserBalance: InvoiceDecimal{balance.Available.Add(balance.Frozen)},
		AvailableBalance: InvoiceDecimal{balance.Available}, UnsettledBalance: InvoiceDecimal{balance.Frozen},
		RemainingBalance: InvoiceDecimal{remaining}, SufficientBalance: !remaining.IsNegative(),
	}
	if selection.product != nil {
		preview.InvoiceOptionID = selection.product.ID
		preview.ReceiptAmountCent = breakdown.InvoiceAmountCNY.Shift(2).StringFixed(0)
		preview.QuoteFingerprint, err = invoiceQuoteFingerprint(cfg, ids, selection, breakdown)
	}
	return preview, err
}

func normalizeInvoiceCreate(input InvoiceCreateInput) (InvoiceCreateInput, string, error) {
	if len(input.RedeemCodeIDs) > 0 {
		return input, "", ErrInvoiceInvalidOrder
	}
	ids, err := normalizeInvoiceOrderIDs(input.PaymentOrderIDs)
	if err != nil {
		return input, "", err
	}
	input.PaymentOrderIDs = ids
	input.RedeemCodeIDs = nil
	input.Category = strings.ToLower(strings.TrimSpace(input.Category))
	input.Seller = strings.ToLower(strings.TrimSpace(input.Seller))
	input.TaxRate = strings.ToUpper(strings.TrimSpace(input.TaxRate))
	input.InvoiceOptionID = strings.TrimSpace(input.InvoiceOptionID)
	if input.InvoiceOptionID != "" {
		// V1 chooses seller, category, and tax rate using the provider's product.
		input.Category, input.Seller, input.TaxRate = "", "", ""
	}
	for _, field := range []struct {
		value  *string
		length int
	}{
		{&input.IdempotencyKey, 128}, {&input.BuyerName, 255}, {&input.BuyerTaxID, 64}, {&input.Category, 16},
		{&input.Seller, 32}, {&input.TaxRate, 16}, {&input.ItemName, 255}, {&input.Specification, 255},
		{&input.Unit, 64}, {&input.Remark, 500}, {&input.InvoiceOptionID, 255}, {&input.QuoteFingerprint, 64},
	} {
		*field.value, err = invoiceText(*field.value, field.length)
		if err != nil {
			return input, "", err
		}
	}
	if input.IdempotencyKey == "" {
		return input, "", infraerrors.BadRequest("INVOICE_IDEMPOTENCY_REQUIRED", "provide an idempotency key for invoice creation")
	}
	if input.InvoiceOptionID == "" && (input.BuyerName == "" || (input.Category == "special" && input.BuyerTaxID == "")) {
		return input, "", infraerrors.BadRequest("INVOICE_INVALID_BUYER", "a buyer name and the required tax identification must be provided")
	}
	canonical := input
	canonical.IdempotencyKey = ""
	canonical.QuoteFingerprint = ""
	// An evolving notice does not change the identity of an existing application.
	canonical.AgreementVersion = ""
	payload, err := json.Marshal(canonical)
	if err != nil {
		return input, "", err
	}
	sum := sha256.Sum256(payload)
	return input, hex.EncodeToString(sum[:]), nil
}

func validateInvoiceProductBuyer(input InvoiceCreateInput, product invoice.ProductOption) error {
	nameLength := utf8.RuneCountInString(input.BuyerName)
	if (product.CompanyNameRequired && nameLength == 0) || nameLength == 1 || nameLength > 200 {
		return infraerrors.BadRequest("INVOICE_INVALID_BUYER", "enter an invoice buyer name of 2 to 200 characters when required or provided")
	}
	if err := validateInvoiceProductTaxID(input.BuyerTaxID, product.InvoiceCategory); err != nil {
		return err
	}
	if utf8.RuneCountInString(input.Specification) > 200 || utf8.RuneCountInString(input.Unit) > 32 ||
		utf8.RuneCountInString(input.Remark) > 300 {
		return infraerrors.BadRequest("INVOICE_INVALID_TEXT", "invoice specification, unit, or remark exceeds its length limit")
	}
	return nil
}

func validateInvoiceProductTaxID(taxID, category string) error {
	if taxID == "" {
		if strings.EqualFold(category, "special") {
			return infraerrors.BadRequest("INVOICE_INVALID_BUYER", "tax identification is required for a special invoice")
		}
		return nil
	}
	if len(taxID) < 15 || len(taxID) > 20 || strings.IndexFunc(taxID, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}) >= 0 {
		return infraerrors.BadRequest("INVOICE_INVALID_BUYER", "tax identification must contain 15 to 20 uppercase letters or digits")
	}
	return nil
}

func (s *InvoiceService) existingInvoice(ctx context.Context, q invoiceQuery, userID int64, key, fingerprint string) (*InvoiceRequest, error) {
	req, err := scanInvoice(q.QueryRowContext(ctx, "SELECT "+invoiceColumns+
		" FROM invoice_requests WHERE user_id = $1 AND idempotency_key = $2", userID, key))
	if errors.Is(err, ErrInvoiceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if req.fingerprint != fingerprint {
		return nil, ErrInvoiceIdempotency
	}
	if err := attachInvoiceOrders(ctx, q, []*InvoiceRequest{req}); err != nil {
		return nil, err
	}
	hideInvoiceInternals(req)
	return req, nil
}

func sameInvoicePricing(a, b InvoiceConfig) bool {
	return a.Enabled == b.Enabled && a.BaseURL == b.BaseURL && a.APIKey == b.APIKey &&
		a.AccountScope == b.AccountScope && a.DefaultItem == b.DefaultItem && a.SurchargePercent.Equal(b.SurchargePercent) &&
		a.CNYToBalanceRate.Equal(b.CNYToBalanceRate) && a.MinAmountCNY.Equal(b.MinAmountCNY) &&
		(!invoice.IsOpenV1(a.BaseURL) || a.optionsRevision == b.optionsRevision)
}

func (s *InvoiceService) Create(ctx context.Context, userID int64, input InvoiceCreateInput) (*InvoiceRequest, bool, error) {
	input, fingerprint, err := normalizeInvoiceCreate(input)
	if err != nil {
		return nil, false, err
	}
	if _, err := s.userBalance(ctx, s.db, userID, false); err != nil {
		return nil, false, err
	}
	cfg, err := s.invoiceConfigForUser(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if existing, err := s.existingInvoice(ctx, s.db, userID, input.IdempotencyKey, fingerprint); err != nil || existing != nil {
		return existing, existing != nil, err
	}
	if input.AgreementVersion != InvoiceAgreementVersion {
		return nil, false, ErrInvoiceAgreementRequired
	}
	opts, err := s.config.ProviderOptions(ctx, cfg)
	if err != nil {
		return nil, false, err
	}
	selection, err := resolveInvoiceQuote(cfg, opts, input.InvoiceOptionID, input.ItemName, input.Category, input.Seller, input.TaxRate)
	if err != nil {
		return nil, false, err
	}
	if selection.product != nil {
		if err := validateInvoiceProductBuyer(input, *selection.product); err != nil {
			return nil, false, err
		}
		if input.QuoteFingerprint == "" {
			return nil, false, infraerrors.Conflict("INVOICE_OPTIONS_CHANGED", "preview the fee before applying for an invoice")
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	currentCfg, err := s.invoiceConfigInTx(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	if !currentCfg.Enabled {
		return nil, false, ErrInvoiceDisabled
	}
	balance, err := s.userBalance(ctx, tx, userID, true)
	if err != nil {
		return nil, false, err
	}
	if existing, err := s.existingInvoice(ctx, tx, userID, input.IdempotencyKey, fingerprint); err != nil || existing != nil {
		return existing, existing != nil, err
	}
	if !sameInvoicePricing(cfg, currentCfg) {
		return nil, false, infraerrors.Conflict("INVOICE_OPTIONS_CHANGED", "invoice configuration has changed; preview the fee again")
	}
	orders, err := invoiceQuoteOrders(ctx, tx, userID, input.PaymentOrderIDs, true)
	if err != nil {
		return nil, false, err
	}
	fee, err := computeInvoiceFee(orders, currentCfg, selection.upstreamRate)
	if err != nil {
		return nil, false, err
	}
	if err := selection.checkAmount(fee.InvoiceAmountCNY.Decimal); err != nil {
		return nil, false, err
	}
	var upstreamOrigin, upstreamAccount, optionLabel, categoryName string
	if selection.product != nil {
		if !configuredInvoiceSource(currentCfg) {
			return nil, false, errInvoiceConfigMissing
		}
		quotedFingerprint, err := invoiceQuoteFingerprint(currentCfg, input.PaymentOrderIDs, selection, fee)
		if err != nil {
			return nil, false, err
		}
		if input.QuoteFingerprint != quotedFingerprint {
			return nil, false, infraerrors.Conflict("INVOICE_OPTIONS_CHANGED", "the invoice quote has changed; preview the fee again")
		}
		input.Category = strings.ToLower(selection.product.InvoiceCategory)
		input.Seller = "default"
		input.TaxRate = decimal.New(int64(selection.product.TaxRateBps), -2).String() + "%"
		upstreamOrigin, upstreamAccount = invoice.BaseURLOrigin(currentCfg.BaseURL), currentCfg.AccountScope
		optionLabel, categoryName = selection.product.Label, selection.product.CategoryName
	}
	if balance.Available.LessThan(fee.FeeBalanceAmount.Decimal) {
		return nil, false, ErrInvoiceBalance
	}
	input.ItemName = selection.item
	invoiceNo := "INV" + time.Now().UTC().Format("20060102") + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
	req, err := scanInvoice(tx.QueryRowContext(ctx, `
		INSERT INTO invoice_requests (
			invoice_no, user_id, user_email, idempotency_key, fingerprint, status, order_count, invoice_amount_cny,
			credited_amount_total, upstream_fee_rate, surcharge_fee_rate, user_fee_rate, cny_to_balance_rate,
			fee_amount_cny, fee_balance_amount, used_override_rate, buyer_name, buyer_tax_id, category, seller, tax_rate,
			item_name, specification, unit, remark, invoice_option_id, upstream_origin, upstream_account, invoice_option_label, category_name
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30)
		RETURNING `+invoiceColumns,
		invoiceNo, userID, balance.Email, input.IdempotencyKey, fingerprint, InvoiceStatusPendingReview, len(orders),
		fee.InvoiceAmountCNY.String(), fee.CreditedAmountTotal.String(), fee.UpstreamFeeRate.String(), fee.SurchargeFeeRate.String(),
		fee.UserFeeRate.String(), fee.CNYToBalanceRate.String(), fee.FeeAmountCNY.String(), fee.FeeBalanceAmount.String(), fee.UsedOverrideRate,
		input.BuyerName, input.BuyerTaxID, input.Category, input.Seller, input.TaxRate,
		input.ItemName, input.Specification, input.Unit, input.Remark, input.InvoiceOptionID, upstreamOrigin, upstreamAccount, optionLabel, categoryName))
	if err != nil {
		return nil, false, err
	}
	for _, order := range orders {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO invoice_request_orders (
				invoice_request_id, payment_order_id, user_id, order_out_trade_no, order_type, order_pay_amount_cny, order_credited_amount
			) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			req.ID, order.ID, userID, order.OutTradeNo, order.OrderType, order.Paid.String(), order.Credited.String())
		if err != nil {
			var pgErr *pq.Error
			if errors.As(err, &pgErr) && pgErr.Constraint == "uq_invoice_request_orders_active_order" {
				err = ErrInvoiceOrderOccupied
			}
			return nil, false, err
		}
	}
	req.FeeLedgerID, err = writeInvoiceLedger(ctx, tx, req, false, "")
	if err != nil {
		return nil, false, err
	}
	req.FeeDeducted = req.FeeLedgerID != nil
	if _, err := tx.ExecContext(ctx, `UPDATE invoice_requests SET fee_deducted = $1, fee_ledger_id = $2 WHERE id = $3`,
		req.FeeDeducted, req.FeeLedgerID, req.ID); err != nil {
		return nil, false, err
	}
	if err := recordInvoiceAudit(ctx, tx, req.ID, userID, "REQUEST_CREATED", input.InvoiceOptionID); err != nil {
		return nil, false, err
	}
	if err := recordInvoiceAudit(ctx, tx, req.ID, userID, "AGREEMENT_ACCEPTED", input.AgreementVersion); err != nil {
		return nil, false, err
	}
	if err := attachInvoiceOrders(ctx, tx, []*InvoiceRequest{req}); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	if req.FeeDeducted {
		s.invalidateInvoiceBalance(ctx, userID)
	}
	hideInvoiceInternals(req)
	return req, false, nil
}

func (s *InvoiceService) invalidateInvoiceBalance(ctx context.Context, userID int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if s.cache != nil {
		if err := s.cache.InvalidateUserBalance(ctx, userID); err != nil {
			slog.Warn("invoice balance cache invalidation failed", "user_id", userID, "error", err)
		}
	}
	if s.auth != nil {
		s.auth.InvalidateAuthCacheByUserID(ctx, userID)
	}
}
