package main

// Transfer module — the one answer to "how does zert move a one-shot copy
// stream through a vm": both copy directions run through it, each with its
// own codec. The pipe, the spawn-failure release and the failure precedence
// are this module's — see ADR-0003.

import (
	"errors"
	"io"
)

// countReader counts the bytes that leave the transfer module's pipe — the
// compressed total a copy path reports to the customer, drained tail
// included.
type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// countWriter counts the bytes that enter the transfer module's pipe — the
// compressed total a copy path reports to the customer.
type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// transferResult pins the failure-precedence rule at this interface (ADR-0003).
func transferResult(sshErr, codecErr error, wording func(error) error) error {
	if sshErr != nil {
		return sshErr
	}
	if codecErr != nil && !errors.Is(codecErr, io.ErrClosedPipe) {
		return wording(codecErr)
	}
	return nil
}

// transferFromVM runs one one-shot copy stream out of the vm: remoteCmd's
// stdout crosses a module-owned pipe into unpack, the copy path's codec
// (extract's untar). The pipe's ownership, the spawn-failure release and
// the failure precedence are ADR-0003's.
func transferFromVM(link vmLink, remoteCmd string, stderr io.Writer, unpack func(io.Reader) error, wording func(error) error) (compressed int64, err error) {
	pr, pw := io.Pipe()
	cr := &countReader{r: pr}
	codecDone := make(chan error, 1)
	go func() {
		err := unpack(cr)
		if err == nil {
			// a codec may stop reading before the stream ends — tar stops at
			// its end-of-archive marker — so drain the tail: the child's
			// stdout copy must finish instead of stalling on a pipe nobody
			// reads anymore, and the drained bytes still count
			_, err = io.Copy(io.Discard, cr)
		}
		if err != nil {
			// abort: close the read end so a still-writing child sees EPIPE
			// and exec's stdout copy unblocks Wait — raw, the codec's own
			// words, because this payload can resurface through the child's
			// failure
			_ = pr.CloseWithError(err)
		}
		codecDone <- err
	}()
	sshErr := execInVM(link, remoteCmd, nil, pw, stderr)
	_ = pw.Close() // the child is gone — or never started: hand the codec its EOF
	codecErr := <-codecDone
	return cr.n, transferResult(sshErr, codecErr, wording)
}

// transferToVM runs one one-shot copy stream into the vm, transferFromVM's
// mirror: pack, the copy path's codec (upload's tar.gz builder), writes the
// local tree across a module-owned pipe into remoteCmd's stdin (ADR-0003).
func transferToVM(link vmLink, remoteCmd string, stdout, stderr io.Writer, pack func(io.Writer) error, wording func(error) error) (compressed int64, err error) {
	pr, pw := io.Pipe()
	cw := &countWriter{w: pw}
	codecDone := make(chan error, 1)
	go func() {
		err := pack(cw)
		if err != nil {
			_ = pw.CloseWithError(err)
		} else {
			_ = pw.Close()
		}
		codecDone <- err
	}()
	sshErr := execInVM(link, remoteCmd, pr, stdout, stderr)
	_ = pr.Close() // the child is gone — or never started: a codec blocked mid-write fails instead of hanging
	codecErr := <-codecDone
	return cw.n, transferResult(sshErr, codecErr, wording)
}
