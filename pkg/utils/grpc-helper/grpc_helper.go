package grpc_helper

import (
	"context"
	"fmt"
	"net"

	"google.golang.org/grpc/peer"
)

func GetIPPortFromGrpc(ctx context.Context) (string, string, error) {
	pr, ok := peer.FromContext(ctx)
	if !ok {
		fmt.Printf("failed to get peer from context")
		return "", "", fmt.Errorf("failed to get peer from context")
	}

	ip, port, err := net.SplitHostPort(pr.Addr.String())
	if err != nil {
		fmt.Printf("failed to split peer address for %v", err)
		return "", "", fmt.Errorf("failed to split peer address for %v", err)
	}

	return ip, port, nil
}
