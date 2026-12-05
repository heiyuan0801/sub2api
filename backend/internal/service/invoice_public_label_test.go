package service

import "testing"

func TestPublicInvoiceOptionLabel(t *testing.T) {
	for _, test := range []struct {
		label string
		want  string
	}{
		{"文化公司 | 手续费6%", "文化公司"},
		{"科技公司｜手续费7%", "科技公司"},
		{"科技公司（上游服务手续费率：7.5％）", "科技公司"},
		{"专用发票｜税率3%｜手续费13%", "专用发票｜税率3%"},
		{"文化公司（电子发票） | 手续费６％ | 生产生活服务", "文化公司（电子发票） | 生产生活服务"},
		{"Software services · Provider fee: 6.5%", "Software services"},
		{"手续费6%", ""},
		{"科技公司（税率 1%）", "科技公司（税率 1%）"},
		{"Software services", "Software services"},
	} {
		t.Run(test.label, func(t *testing.T) {
			if got := publicInvoiceOptionLabel(test.label); got != test.want {
				t.Errorf("publicInvoiceOptionLabel() = %q, want %q", got, test.want)
			}
		})
	}
}
