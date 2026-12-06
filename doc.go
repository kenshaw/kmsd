// Package kmsd answers the Key Management Service protocol, which Windows and
// Office use to activate a volume licensed copy. It is a port of vlmcsd to Go.
//
// The package will hold the KMS messages of protocol versions 4, 5 and 6 and
// the policy that builds a response. docs/PLAN.md holds the order of work,
// and docs/decisions/D005-the-packages.md lists the packages.
package kmsd
