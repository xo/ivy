module github.com/xo/ivy/test

go 1.27.4

require (
	github.com/chromedp/cdproto v0.162.4
	github.com/chromedp/chromedp v0.24.8
	github.com/xo/ivy v0.0.0
	github.com/xo/ivy/artborders v0.0.0
	github.com/xo/okage v0.26.4
	github.com/xo/transit v0.13.1
	github.com/xo/transit/grammars/bash v0.13.1
	github.com/xo/transit/grammars/c v0.13.1
	github.com/xo/transit/grammars/cpp v0.13.1
	github.com/xo/transit/grammars/go v0.13.1
	github.com/xo/transit/grammars/html v0.13.1
	github.com/xo/transit/grammars/java v0.13.1
	github.com/xo/transit/grammars/javascript v0.13.1
	github.com/xo/transit/grammars/json v0.13.1
	github.com/xo/transit/grammars/python v0.13.1
	github.com/xo/transit/grammars/ruby v0.13.1
	github.com/xo/transit/grammars/rust v0.13.1
	github.com/xo/transit/grammars/sql v0.13.1
	github.com/xo/transit/grammars/typescript v0.13.1
	github.com/xo/transit/styles v0.13.1
	golang.org/x/image v0.49.0
)

require (
	github.com/go-json-experiment/json v1.27.2 // indirect
	github.com/xo/magic v0.10.5 // indirect
	golang.org/x/crypto v0.62.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace (
	github.com/xo/ivy => ../
	github.com/xo/ivy/artborders => ../artborders
)
