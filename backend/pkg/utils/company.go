package utils

import "context"

type companyKey struct{}

// WithCompany records which company a request belongs to. The auth middleware sets
// it from the token; repositories read it so every query is limited to that company.
func WithCompany(ctx context.Context, companyID int64) context.Context {
	return context.WithValue(ctx, companyKey{}, companyID)
}

// CompanyFrom returns the company set by WithCompany, or 0 when none was set.
// No company has id 0, so a query run without one matches no rows.
func CompanyFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(companyKey{}).(int64)
	return id
}
