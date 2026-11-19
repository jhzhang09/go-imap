package imapclient_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

func TestSearch(t *testing.T) {
	client, server := newClientServerPair(t, imap.ConnStateSelected)
	defer client.Close()
	defer server.Close()

	criteria := imap.SearchCriteria{
		Header: []imap.SearchCriteriaHeaderField{{
			Key:   "Message-Id",
			Value: "<191101702316132@example.com>",
		}},
	}
	data, err := client.Search(&criteria, nil).Wait()
	if err != nil {
		t.Fatalf("Search().Wait() = %v", err)
	}
	seqSet, ok := data.All.(imap.SeqSet)
	if !ok {
		t.Fatalf("SearchData.All = %T, want SeqSet", data.All)
	}
	nums, _ := seqSet.Nums()
	want := []uint32{1}
	if !reflect.DeepEqual(nums, want) {
		t.Errorf("SearchData.All.Nums() = %v, want %v", nums, want)
	}
}

func TestESearch(t *testing.T) {
	client, server := newClientServerPair(t, imap.ConnStateSelected)
	defer client.Close()
	defer server.Close()

	if !client.Caps().Has(imap.CapESearch) {
		t.Skip("server doesn't support ESEARCH")
	}

	criteria := imap.SearchCriteria{
		Header: []imap.SearchCriteriaHeaderField{{
			Key:   "Message-Id",
			Value: "<191101702316132@example.com>",
		}},
	}
	options := imap.SearchOptions{
		ReturnCount: true,
	}
	data, err := client.Search(&criteria, &options).Wait()
	if err != nil {
		t.Fatalf("Search().Wait() = %v", err)
	}
	if want := uint32(1); data.Count != want {
		t.Errorf("Count = %v, want %v", data.Count, want)
	}
}

// 263Mail rejects SEARCH HEADER "Message-ID" with NO, accepting only an
// unquoted header atom; non-atom names (e.g. containing spaces) stay quoted.
func TestSearchHeaderAtomEncoding(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
		want string
	}{
		{name: "atom", key: "Message-ID", want: `UID SEARCH HEADER Message-ID "<a@x>"`},
		{name: "non-atom", key: "X Header", want: `UID SEARCH HEADER "X Header" "<a@x>"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientConn, serverConn := net.Pipe()
			defer serverConn.Close()
			reqCh := make(chan string, 1)
			go func() {
				io.WriteString(serverConn, "* OK [CAPABILITY IMAP4rev1] ready\r\n")
				r := bufio.NewReader(serverConn)
				for {
					req, err := r.ReadString('\n')
					if err != nil {
						return
					}
					reqCh <- strings.TrimRight(req, "\r\n")
					tag := strings.Fields(req)[0]
					fmt.Fprintf(serverConn, "%s OK UID SEARCH Completed\r\n", tag)
				}
			}()

			c := imapclient.New(clientConn, nil)
			defer c.Close()

			_, err := c.UIDSearch(&imap.SearchCriteria{
				Header: []imap.SearchCriteriaHeaderField{{Key: tc.key, Value: "<a@x>"}},
			}, nil).Wait()
			if err != nil {
				t.Fatalf("UIDSearch: %v", err)
			}
			got := <-reqCh
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("wire command = %q, want suffix %q", got, tc.want)
			}
		})
	}
}
