// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package clients

import (
	"crypto/tls"
	"io"
	"io/ioutil"
	"net/http"
	"time"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/utils/log"
)

// NewHttpsClientWithoutCerts new http client without certificates
func NewHttpsClientWithoutCerts() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			MaxIdleConnsPerHost:   100,              // max connections per host
			TLSHandshakeTimeout:   60 * time.Second, // tls handshake timeout
			ResponseHeaderTimeout: 60 * time.Second, // response header timeout
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		},
	}
}

// NewRequest new request
func NewRequest(method string, path string, headers map[string][]string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, path, body)
	if err != nil {
		return nil, err
	}

	if headers != nil {
		for k, values := range headers {
			for _, value := range values {
				req.Header.Set(k, value)
			}
		}
	}

	req.Close = true
	return req, nil
}

// DoRequest do request
func DoRequest(client *http.Client, request *http.Request) (code int, buf []byte, respHeader http.Header, err error) {
	var resp *http.Response
	for retry := 0; retry < 3; retry++ {
		resp, err = client.Do(request)
		if err != nil {
			log.SugarLogger.Errorf("Do request failed, retry: %d, error: %s", retry, err.Error())
			time.Sleep(1 * time.Second)
		} else {
			break
		}
	}

	if err != nil || resp == nil {
		return
	}

	defer func() {
		if er := resp.Body.Close(); er != nil {
			return
		}
	}()
	code = resp.StatusCode
	respHeader = resp.Header
	buf, err = ioutil.ReadAll(resp.Body)
	if err != nil {
		log.SugarLogger.Errorf("Failed to read resp body with error: %s", err.Error())
	}
	return
}
