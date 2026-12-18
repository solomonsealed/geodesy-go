# Test data

| File | What it is | From |
|---|---|---|
| `datum_shifts.txt` | The operations PROJ 9.7.1 chooses between seven frames, and 420 points it shifts | geozarr-go `testdata/datum_shifts.txt`; its header has the commands |
| `vgrid_regional.gtx`, `vgrid_global.gtx` | Small synthetic grids, with nodes without data | geozarr-go `testdata`; `vgrid_test.go` describes them |
| `crs_meta.json.gz` | For every built-in code, the WKT GDAL writes and the grid mapping rioxarray writes | geozarr-go `crs_meta.json.gz`, from `consistency/gen_crs_meta.py` |
| `us_noaa_g2018u0_seattle.gtx` | GEOID18's nodes from 123°W to 121.5°W and 47°N to 48.2°N: 92 × 74 at 1′ | PROJ CDN `us_noaa_g2018u0.tif` |
| `us_nga_egm08_25_seattle.gtx` | EGM2008's nodes over the same area: 38 × 31 at 2.5′ | PROJ CDN `us_nga_egm08_25.tif` |

The two geoid windows were cut from the CDN's files on 17 December 2026,
whose SHA-256 sums were

```
fa9a407ac7ee3f5a3694008e4bcd09ce9cc250452f0c3b11700a4960340abce2  us_noaa_g2018u0.tif
4191d471eefebf24091b56dbc604353cb3b8cf8cc70e448bb9ae56a272bef17a  us_nga_egm08_25.tif
```

with

```sh
cd projgrid && go run ./internal/cmd/cropgrids -grids DIR -out ../testdata
```

They hold the nodes projgrid reads, as float32, so the heights PROJ 9.7.1's
`vgridshift` gives with them equal those it gives with the CDN's GeoTIFFs, to
all 9 decimals `cct -d 9` prints, at the points of `projgrid_test.go`.
