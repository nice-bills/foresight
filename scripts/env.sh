# source me: puts Go + foresight bin on PATH, low-memory build settings
export PATH="$HOME/.local/share/mise/installs/go/1.25.14/bin:/home/bills/code/foresight/bin:$PATH"
export GOFLAGS="-p=3"
export GOMAXPROCS=4
export GOGC=50
export GOPROXY="https://proxy.golang.org,direct"
export GNOROOT=/home/bills/code/foresight/.cache/gno
