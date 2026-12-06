package main

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

func writePem(path, typ string, der []byte) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := pem.Encode(f, &pem.Block{Type: typ, Bytes: der}); err != nil {
		panic(err)
	}
}

func main() {
	out := "certs"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		panic(err)
	}

	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	caTpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "HTC Weather Local CA", Organization: []string{"htcweather-local"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	if err != nil {
		panic(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		panic(err)
	}

	srvKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	srvTpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "api.accuweather.com"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(3, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{
			"api.accuweather.com",
			"htc2.accu-weather.com",
			"accuweather.com",
			"www.accuweather.com",
			"htc-mobile.mywtv.cn",
			"3g.mywtv.cn",
			"webapi.weather.com.cn",
		},
	}
	srvDER, err := x509.CreateCertificate(rand.Reader, srvTpl, caCert, &srvKey.PublicKey, caKey)
	if err != nil {
		panic(err)
	}

	writePem(filepath.Join(out, "ca.pem"), "CERTIFICATE", caDER)
	writePem(filepath.Join(out, "ca-key.pem"), "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(caKey))
	writePem(filepath.Join(out, "server.pem"), "CERTIFICATE", srvDER)
	writePem(filepath.Join(out, "server-key.pem"), "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(srvKey))

	// Android's cacerts filename uses the OpenSSL "subject_hash_old":
	// md5(DER of subject), first 4 bytes as little-endian uint32, hex.
	sum := md5.Sum(caCert.RawSubject)
	old := binary.LittleEndian.Uint32(sum[:4])
	fmt.Printf("%08x.0\n", old)
}
