#!/bin/bash

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )

#export PATH=$WORKSPACE/../buildbox/go-1.16.6/bin:$PATH
export GOPROXY=https://cmc.centralrepo.rnd.huawei.com/cbu-go,direct
export GO111MODULE=on
export GOSUMDB=off
export GONOSUMDB=*

cd $SCRIPT_DIR/../cmd

ls

CGO_CFLAGS="-fstack-protector-strong -D_FORTIFY_SOURCE=2 -O2" go build -buildmode=pie -o auxproxy --ldflags '-linkmode "external" -extldflags "-Wl,-z,now"' auxproxy.go
strip auxproxy
if [ $? != 0 ]; then
    echo " execution build.sh failed!"
    exit 1
fi
    echo " execution build.sh success!"

