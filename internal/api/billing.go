package api

import "context"

// BillingBalance is GET /api/cloud-billing/balance (upstream handler
// cloud_billing.go proxies /api/v1/billing/balance unchanged, so the
// fields are best-effort: balance_usd / currency when present).
type BillingBalance struct {
	BalanceUSD float64 `json:"balance_usd"`
	Currency   string  `json:"currency"`
}

func (c *Client) GetBillingBalance(ctx context.Context) (BillingBalance, error) {
	var b BillingBalance
	if err := c.GetJSON(ctx, "/api/cloud-billing/balance", &b); err != nil {
		return BillingBalance{}, err
	}
	return b, nil
}
