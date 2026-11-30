package wire

import uidraft "example.invalid/gorazana/ui-phase0-contract"

// GenericProbe deliberately has no tstype override. It remains in this
// isolated Go package and the separate expected-failure generation config.
// tygo v0.2.21 + fallback_type: never emits an unsatisfiable generic constraint.
type GenericProbe struct {
	Response uidraft.DataResponse[uidraft.MemberListData] `json:"response"`
}
