package payments

import (
	"context"
	"github.com/jackc/pgx/v5"
	"strconv"
)

func financeRouteScope(original Registration, r SellerFinanceRegistration) map[string]string {
	scope := machineAuthorityScope(original)
	v := r.Channel.route
	scope["finance_profile"] = SellerFinanceProfile
	scope["finance_route_ref"] = r.Ref
	scope["finance_route_revision"] = v.Revision
	scope["finance_route_hash"] = v.Digest()
	scope["finance_kind"] = v.Kind
	scope["commission_bps"] = strconv.FormatInt(v.CommissionBPS, 10)
	scope["channel_cost_policy"] = v.CostPolicy
	scope["seller_account_hash"] = hashAccount(v.SellerAccount)
	scope["platform_commission_account_hash"] = hashAccount(v.PlatformAccount)
	return scope
}
func (s *SellerFinanceService) requireRouteTx(ctx context.Context, tx pgx.Tx, o machineOrder, original Registration, r SellerFinanceRegistration) error {
	if r.OriginalCapability != original.CapabilityRef || !r.Channel.route.ValidAt(original.Channel.binding, o.Now, true) {
		return ErrBinding
	}
	if e := requireMachineAuthorityTx(ctx, tx, original, o.Buyer, o.Now, false); e != nil {
		return e
	}
	_, e := reviewedRefundEvidenceTx(ctx, tx, o.Buyer, o.Seller, r.Channel.route.Evidence, r.Channel.route.EvidenceHash, "ORIGINAL_SELLER_FINANCE_ROUTE_1", o.Now, financeRouteScope(original, r))
	return e
}
func financeActorStillCurrentTx(ctx context.Context, tx pgx.Tx, user, role, buyer, seller string) error {
	var ok bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM p11.users u JOIN p11.role_grants r ON r.user_id=u.id AND r.role_code=$2 AND r.scope_ref='self' AND r.revoked_at IS NULL AND (r.expires_at IS NULL OR r.expires_at>clock_timestamp()) WHERE u.id=$1 AND u.state='ACTIVE' AND u.id NOT IN($3,$4))`, user, role, buyer, seller).Scan(&ok)
	if e != nil {
		return e
	}
	if !ok {
		return ErrBinding
	}
	return nil
}
