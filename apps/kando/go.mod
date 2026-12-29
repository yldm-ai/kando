module kando/apps/kando

go 1.27.5

tool (
	github.com/nsgo-dev/nsgo-tsx/cmd/nsgo-tsx
	github.com/nsgo-dev/nsgo/cmd/nsgo
)

require (
	github.com/aws/aws-sdk-go-v2 v1.51.2
	github.com/aws/aws-sdk-go-v2/credentials v1.22.3
	github.com/aws/aws-sdk-go-v2/service/s3 v1.119.3
	github.com/aws/smithy-go v1.32.0
	github.com/cloudsoda/go-smb2 v0.0.0-20261105190815-95be04a983b8
	github.com/getsentry/sentry-go v0.50.1
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/nsgo-dev/nsgo v0.8.0
	github.com/nsgo-dev/nsgo-tsx v0.2.1-0.20261228182024-cefc32f8b32a
	github.com/pkg/sftp v1.13.13
	github.com/yldm-ai/ai-logo/nsgo v1.24.1-0.20261228182117-5b890524c8d1
	github.com/yldm-tech/nodra v1.7.0
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/crypto v0.62.0
	golang.org/x/image v0.49.0
	golang.org/x/net v0.65.0
	golang.org/x/oauth2 v0.38.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
	kando/packages/core v0.0.0
	kando/packages/media v0.0.0
	kando/packages/remotefs v0.0.0
	kando/packages/study v0.0.0
	kando/packages/sync v0.0.0
	kando/packages/track v0.0.0
	rsc.io/qr v0.2.0
)

replace (
	kando/packages/core => ../../packages/core
	kando/packages/media => ../../packages/media
	kando/packages/remotefs => ../../packages/remotefs
	kando/packages/study => ../../packages/study
	kando/packages/sync => ../../packages/sync
	kando/packages/track => ../../packages/track
)

require (
	cloud.google.com/go/compute/metadata v0.10.0 // indirect
	github.com/MoeForge/moego v0.1.0-alpha.3 // indirect
	github.com/MoeForge/moejs v0.2.0-alpha.5 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.8.2 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.8.20 // indirect
	github.com/aws/aws-sdk-go-v2/internal/v4a v1.5.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.13.32 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/checksum v1.11.21 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.14.20 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/s3shared v1.21.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudsoda/sddl v0.0.0-20261105185302-1c8f96799263 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/evanw/esbuild v0.28.2 // indirect
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/gdamore/tcell/v3 v3.6.0 // indirect
	github.com/geoffgarside/ber v1.1.0 // indirect
	github.com/go-ego/gse v1.3.4 // indirect
	github.com/go-sourcemap/sourcemap v2.1.4+incompatible // indirect
	github.com/gofrs/flock v0.13.1 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/licenseclassifier/v2 v2.0.0 // indirect
	github.com/hashicorp/go-uuid v1.0.3 // indirect
	github.com/ikawaha/kagome-dict v1.1.8 // indirect
	github.com/ikawaha/kagome-dict/ipa v1.2.7 // indirect
	github.com/ikawaha/kagome/v2 v2.11.1 // indirect
	github.com/jcmturner/aescts/v2 v2.0.0 // indirect
	github.com/jcmturner/dnsutils/v2 v2.0.0 // indirect
	github.com/jcmturner/gofork v1.7.6 // indirect
	github.com/jcmturner/goidentity/v6 v6.0.1 // indirect
	github.com/jcmturner/gokrb5/v8 v8.4.4 // indirect
	github.com/jcmturner/rpc/v2 v2.0.3 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/makiuchi-d/gozxing v0.1.1 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/sergi/go-diff v1.4.5 // indirect
	github.com/studio-b12/gowebdav v0.13.0 // indirect
	github.com/vcaesar/cedar v0.50.1 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	github.com/yuin/goldmark v1.8.7 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/xerrors v0.0.0-20240903120638-7835f813f4da // indirect
)
