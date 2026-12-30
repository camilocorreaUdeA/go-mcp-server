// Package httpretry provides retry policy helpers for hashicorp/go-retryablehttp.
package httpretry

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"syscall"
)

// Match net/http and crypto/tls error strings where there is no stable sentinel (aligned with go-retryablehttp).
var (
	redirectsErrorRe = regexp.MustCompile(`stopped after \d+ redirects\z`)
	schemeErrorRe    = regexp.MustCompile(`unsupported protocol scheme`)
	headerErrorRe    = regexp.MustCompile(`invalid header`)
	certTrustErrorRe = regexp.MustCompile(`certificate is not trusted`)
)

// CheckRetry is a go-retryablehttp policy: idempotent-aware status retries, conservative POST/PATCH on transport errors.
func CheckRetry(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		return retryAfterTransportFailure(resp, err)
	}
	if resp == nil || resp.Request == nil {
		return false, nil
	}
	if m := resp.Request.Method; m == http.MethodPost || m == http.MethodPatch {
		return false, nil
	}
	return resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout, nil
}

func retryAfterTransportFailure(resp *http.Response, err error) (bool, error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false, err
	}
	if isNonRetryableRequestError(err) {
		return false, nil
	}
	method, known := requestMethodFromResponse(resp)
	if known && isNonIdempotentHTTPMethod(method) {
		return isRetryableTransientNetworkError(err), nil
	}
	if known {
		return isRetryableTransientNetworkError(err) || isAmbiguousRetryableTransportError(err), nil
	}
	return isRetryableTransientNetworkError(err), nil
}

func requestMethodFromResponse(resp *http.Response) (string, bool) {
	if resp == nil || resp.Request == nil {
		return "", false
	}
	return resp.Request.Method, true
}

func isNonIdempotentHTTPMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPatch
}

func isAmbiguousRetryableTransportError(err error) bool {
	return err != nil && !isRetryableTransientNetworkError(err) && !isNonRetryableRequestError(err)
}

func isNonRetryableRequestError(err error) bool {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		if redirectsErrorRe.MatchString(uerr.Error()) ||
			schemeErrorRe.MatchString(uerr.Error()) ||
			headerErrorRe.MatchString(uerr.Error()) ||
			certTrustErrorRe.MatchString(uerr.Error()) {
			return true
		}
		if uerr.Err != nil && isTLSCertificateError(uerr.Err) {
			return true
		}
		return false
	}
	return isTLSCertificateError(err)
}

func isTLSCertificateError(err error) bool {
	var cve *tls.CertificateVerificationError
	if errors.As(err, &cve) {
		return true
	}
	var ua x509.UnknownAuthorityError
	if errors.As(err, &ua) {
		return true
	}

	var he x509.HostnameError
	return errors.As(err, &he)
}

func isRetryableTransientNetworkError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		if opErr.Timeout() {
			return true
		}
		return isRetryableSyscallErr(opErr.Err)
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && (dnsErr.IsTemporary || dnsErr.IsTimeout) {
		return true
	}
	return false
}

func isRetryableSyscallErr(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch errno {
	case syscall.ECONNRESET, syscall.ECONNREFUSED, syscall.EPIPE,
		syscall.ETIMEDOUT, syscall.ECONNABORTED, syscall.EHOSTUNREACH, syscall.ENETUNREACH:
		return true
	default:
		return false
	}
}
