module github.com/shuwudow/NeuroBox

go 1.27.1

require (
	github.com/coder/websocket v1.8.15
	github.com/shuwudow/neuro-sdk-go v0.0.0
)

require github.com/google/jsonschema-go v0.4.4 // indirect

replace github.com/shuwudow/neuro-sdk-go => ./third_party/neuro-sdk-go
