// Command test-ca writes a throwaway certificate authority and a TLS pair it
// signs for localhost, for the browser suite: the OIDC mode of the platform serves
// https, as R4 has it, and the platform trusts the authority to reach the test
// provider. A helper of the tests and of CI: no image a release builds holds it.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

const (
	usage = "usage: test-ca --dir <directory>\n"
	// lifetime is how long a pair is good for, and renewBefore how little of it must
	// be left for an existing pair to be kept: a run never starts with a pair that
	// expires in the middle of it.
	lifetime    = 48 * time.Hour
	renewBefore = 24 * time.Hour

	caFile   = "ca.crt"
	certFile = "tls.crt"
	keyFile  = "tls.key"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, time.Now()))
}

// run is main with its arguments, outputs and clock passed in. Its result is the
// exit code: 0 the files are there, 1 a failure while writing them, 2 a command
// line it refuses.
func run(args []string, stdout, stderr io.Writer, now time.Time) int {
	flags := flag.NewFlagSet("test-ca", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "the directory the three files are written to: "+caFile+", "+certFile+" and "+keyFile)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *dir == "" || flags.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if goodFor(*dir, now) {
		fmt.Fprintf(stdout, "test-ca: kept the pair in %s\n", *dir)
		return 0
	}
	if err := write(*dir, now); err != nil {
		fmt.Fprintf(stderr, "test-ca: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "test-ca: wrote a pair for localhost in %s\n", *dir)
	return 0
}

// goodFor says whether the directory holds a pair that is loadable and has more than
// renewBefore left.
func goodFor(dir string, now time.Time) bool {
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, certFile), filepath.Join(dir, keyFile))
	if err != nil {
		return false
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, caFile)); err != nil {
		return false
	}
	return leaf.NotAfter.Sub(now) > renewBefore
}

func write(dir string, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "quorum-platform browser suite CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(lifetime),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return err
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leafTemplate := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(lifetime),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTemplate, ca, &key.PublicKey, caKey)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	// The key is written last, so that a pair is complete only once it is there.
	for _, file := range []struct {
		name string
		mode os.FileMode
		kind string
		der  []byte
	}{
		{caFile, 0o644, "CERTIFICATE", caDER},
		{certFile, 0o644, "CERTIFICATE", leafDER},
		{keyFile, 0o600, "PRIVATE KEY", keyDER},
	} {
		if err := os.WriteFile(filepath.Join(dir, file.name), pem.EncodeToMemory(&pem.Block{Type: file.kind, Bytes: file.der}), file.mode); err != nil {
			return err
		}
	}
	return nil
}

// serial is a random serial number of 64 bits.
func serial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 63))
	if err != nil {
		panic(err) // Never fails since Go 1.24: a broken source ends the process.
	}
	return n.Add(n, big.NewInt(1))
}
