package versioning

import (
	"encoding/json"

	"github.com/solo-io/customer360/internal/db"
)

// EnvironmentSnapshot is the JSON shape stored in
// account_environment_versions.snapshot.
//
// We use the db row types directly to keep the snapshot lossless across schema
// changes. Reading old snapshots will tolerate extra fields; if columns are
// dropped, older snapshots simply carry data the live schema no longer knows
// how to use, which is fine because we only revert by writing back through
// the live tables.
type EnvironmentSnapshot struct {
	Environment db.AccountEnvironment   `json:"environment"`
	Products    []db.EnvironmentProduct `json:"products"`
	Clusters    []db.EnvironmentCluster `json:"clusters"`
}

// BuildEnvironmentSnapshot serializes the live state of an environment plus its
// products and clusters to JSONB-storable bytes.
func BuildEnvironmentSnapshot(
	env db.AccountEnvironment,
	products []db.EnvironmentProduct,
	clusters []db.EnvironmentCluster,
) ([]byte, error) {
	return json.Marshal(EnvironmentSnapshot{
		Environment: env,
		Products:    products,
		Clusters:    clusters,
	})
}

// ParseEnvironmentSnapshot deserializes a snapshot stored in the DB.
func ParseEnvironmentSnapshot(raw []byte) (EnvironmentSnapshot, error) {
	var s EnvironmentSnapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return EnvironmentSnapshot{}, err
	}
	return s, nil
}
