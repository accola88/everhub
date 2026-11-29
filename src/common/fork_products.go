package common

// Product types of the devices this fork adds. They live in their own file so that common.go stays as upstream ships
// it. An upstream constant with the same name stops the build; an upstream constant with the same number does not –
// check docs/FORK.md on every upstream merge.
const (
	ProductTypeScufOmegaWU     = 607
	ProductTypeScufOmegaW      = 608
	ProductTypeScufOmegaDongle = 609

	// SABRE v3 PRO ergonomic (2b3f) and its receiver (2b42); upstream's own SABRE v3 PRO driver uses
	// ProductTypeSabreV3ProW / ProductTypeSabreV3ProWU (253 / 254) for another model
	ProductTypeSabreV3ProErgoWU     = 610
	ProductTypeSabreV3ProErgoW      = 611
	ProductTypeSabreV3ProErgoDongle = 612

	// AVerMedia Live Gamer Ultra 2.1
	ProductTypeGC553G2 = 701
)
