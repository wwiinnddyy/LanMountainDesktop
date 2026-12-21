module github.com/LanMountain/LanMountainDesktop

go 1.27.3

tool github.com/egoist/mygo/cmd/mygo

require (
	github.com/Tinadec/TinadecUI/mygo v0.0.0
	github.com/egoist/mygo v1.0.0-beta.11.0.20261211072930-c4e4f37e9c2d
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/dlclark/regexp2/v2 v2.11.0 // indirect
	github.com/dop251/goja v0.0.0-20261220122146-9812e7653544 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-sourcemap/sourcemap v2.1.3+incompatible // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/google/pprof v0.0.0-20230207041349-798e818bf904 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/tetratelabs/wazero v1.12.0 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

replace (
	github.com/Tinadec/TinadecUI/mygo => ../../agent/TinadecUI/mygo
	github.com/egoist/mygo => ../../mygo!!!!!/mygo
)
