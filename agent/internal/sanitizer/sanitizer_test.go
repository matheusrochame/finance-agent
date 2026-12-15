package sanitizer

import "testing"

func TestMaskBankDataRule4(t *testing.T) {
	cases := []struct {
		in string
	}{
		{"Conta 341/1367/28507-2 confirmada"},
		{"Boleto BOL:06536807430339161399155682806015866738413965314 pago"},
		{"Código 27321216251602049680340661525918481134145421638"},
		{"Transferido para agência 1234 conta corrente 56789-0"},
	}
	for _, tc := range cases {
		if !ContainsUnmaskedBankData(tc.in) {
			t.Fatalf("expected input %q to be detected as unmasked bank data", tc.in)
		}
		out := MaskBankData(tc.in)
		if ContainsUnmaskedBankData(out) {
			t.Fatalf("expected masked output %q to contain zero unmasked bank data", out)
		}
	}
}
