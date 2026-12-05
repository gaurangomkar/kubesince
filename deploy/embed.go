// Package deploy holds the RBAC manifest the CLI prints.
package deploy

import _ "embed"

// RBAC is the ClusterRole and the namespaced Role.
//
//go:embed rbac.yaml
var RBAC string
