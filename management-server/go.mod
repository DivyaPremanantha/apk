module github.com/wso2/apk/management-server

go 1.23.11

require (
	github.com/envoyproxy/go-control-plane v0.13.4
	github.com/pelletier/go-toml v1.9.5
	github.com/sirupsen/logrus v1.9.3
	github.com/wso2/apk/adapter v0.0.0-20231214082511-af2c8b8a19f1
	google.golang.org/grpc v1.70.0
	google.golang.org/protobuf v1.36.5
)

replace github.com/wso2/apk/adapter => ../adapter

require (
	github.com/census-instrumentation/opencensus-proto v0.4.1 // indirect
	github.com/cncf/xds/go v0.0.0-20250121191232-2f005788dc42 // indirect
	github.com/envoyproxy/protoc-gen-validate v1.2.1 // indirect
	github.com/golang/protobuf v1.5.4 // indirect
	golang.org/x/net v0.42.0 // indirect
	golang.org/x/sys v0.34.0 // indirect
	golang.org/x/text v0.27.0 // indirect
	google.golang.org/genproto v0.0.0-20230731193218-e0aa005b6bdf // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20250224174004-546df14abb99 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20250224174004-546df14abb99 // indirect
	gopkg.in/natefinch/lumberjack.v2 v2.2.1 // indirect
)
