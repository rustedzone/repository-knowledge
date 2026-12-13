# Domains and capabilities

Only a `PENDING` approval can move to `APPROVED`,
and that transition records the approving actor in `ApprovedBy`. Only an
approved approval can move to `PROVISIONED` or `FAILED`. The domain returns
`ErrInvalidApprovalTransition` when a transition starts in the wrong state.

See [the domain transitions](../internal/domain/approval.go) and
[their tests](../internal/domain/approval_test.go).

- Groups organize access.
- Permissions are synchronized with Keto.
