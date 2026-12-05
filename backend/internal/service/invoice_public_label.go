package service

import (
	"regexp"
	"strings"
)

var invoiceFeeInOptionLabel = regexp.MustCompile(
	`(?i)[\s\p{Zs}]*(?:[|｜·•,，;；][\s\p{Zs}]*)?(?:[（(]\s*)?` +
		`(?:(?:上游|平台)?(?:服务)?手续费(?:率)?|(?:上游|平台)?(?:服务费率|费率)|平台(?:附加费(?:率)?|加收)|` +
		`\b(?:(?:upstream|provider|service|processing|platform)\s+)?(?:fees?(?:\s+rate)?|surcharge|markup))` +
		`\s*(?:[:：=为]\s*)?[+＋]?[0-9０-９]+(?:[.．][0-9０-９]+)?\s*[%％](?:\s*[）)])?`,
)

// The provider may put its fee in the display name, apart from the fee field.
// Keep the product name and unrelated percentages, such as the invoice tax rate.
func publicInvoiceOptionLabel(label string) string {
	clean := invoiceFeeInOptionLabel.ReplaceAllString(label, "")
	if clean == label {
		return label
	}
	return strings.Trim(strings.TrimSpace(clean), " |｜·•,，;；")
}
