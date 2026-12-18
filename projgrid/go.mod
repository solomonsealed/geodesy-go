module github.com/solomonsealed/geodesy-go/projgrid

go 1.26

require (
	github.com/solomonsealed/geodesy-go v0.0.0-00010101000000-000000000000
	github.com/solomonsealed/geotiff-go v0.1.0
	github.com/solomonsealed/zarr-go v0.3.0
)

require (
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/ulikunitz/xz v0.5.18 // indirect
)

// Here, this module builds against the geodesy-go beside it; where it is a
// dependency, Go ignores the replace and takes the geodesy-go required above.
replace github.com/solomonsealed/geodesy-go => ../
