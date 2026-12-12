module github.com/xo/ivy/test

go 1.27.4

require (
	github.com/chromedp/cdproto v0.160.12
	github.com/chromedp/chromedp v0.24.0
	github.com/xo/ivy v0.0.0
	github.com/xo/ivy/artborders v0.0.0
	github.com/xo/okage v0.26.2
	github.com/xo/transit v0.7.9
	github.com/xo/transit/grammars/bash v0.7.9
	github.com/xo/transit/grammars/c v0.7.9
	github.com/xo/transit/grammars/cpp v0.7.9
	github.com/xo/transit/grammars/go v0.7.9
	github.com/xo/transit/grammars/html v0.7.9
	github.com/xo/transit/grammars/java v0.7.9
	github.com/xo/transit/grammars/javascript v0.7.9
	github.com/xo/transit/grammars/json v0.7.9
	github.com/xo/transit/grammars/python v0.7.9
	github.com/xo/transit/grammars/ruby v0.7.9
	github.com/xo/transit/grammars/rust v0.7.9
	github.com/xo/transit/grammars/sql v0.7.9
	github.com/xo/transit/grammars/typescript v0.7.9
	github.com/xo/transit/styles v0.7.9
	golang.org/x/image v0.48.0
)

require (
	github.com/go-json-experiment/json v0.0.0-20260213210345-44df1a37e875 // indirect
	github.com/xo/magic v0.9.2 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace (
	github.com/xo/ivy => ../
	github.com/xo/ivy/artborders => ../artborders
)
