package contracts

import "testing"

func TestLabelSettingDeclaresANormalisedTenantSetting(t *testing.T) {
	d := LabelSetting("receivables", "customer")
	if d.Key != "receivables.labels.customer" || d.Type != SettingString || len(d.Scopes) != 1 || d.Scopes[0] != SettingTenant || d.Normalise == nil || !d.Operator {
		t.Fatalf("definition = %+v", d)
	}
	if got, err := d.Normalise("fr: Payeur | Payeurs; en: Fee payer | Fee payers"); err != nil || got != "en: Fee payer | Fee payers; fr: Payeur | Payeurs" {
		t.Fatalf("Normalise = %q %v", got, err)
	}
}
