# STARGAZER 

![GIF preview](./show_case/example_1.gif)


## Usage example

```
go run ./cmd/sync -source jwst

go run ./cmd/tui -source jwst

go run ./cmd/rendercandidate -source jwst -target "NGC 3132"
go run ./cmd/rendercandidate   -source jwst   -target "2021AEFX"   -preset-name jwst_auto_test   -mode sqrt   -auto-wb 
```