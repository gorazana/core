package financetest

import (
	"context"
	"testing"
)

func TestFakeReceivablesPassesTheContract(t *testing.T) {
	for _, currency := range []string{"XAF", "EUR"} {
		ReceivablesPostingContract(t, context.Background(), NewReceivables(), "person-1", currency)
	}
}
