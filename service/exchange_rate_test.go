package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseFrankfurterRate(t *testing.T) {
	rate, err := parseFrankfurterRate(strings.NewReader(`{"amount":1.0,"base":"USD","rates":{"CNY":7.1234}}`))
	require.NoError(t, err)
	require.InDelta(t, 7.1234, rate, 1e-9)

	_, err = parseFrankfurterRate(strings.NewReader(`{"base":"USD","rates":{}}`))
	require.Error(t, err)

	_, err = parseFrankfurterRate(strings.NewReader(`{"base":"USD","rates":{"CNY":0}}`))
	require.Error(t, err)

	_, err = parseFrankfurterRate(strings.NewReader(`not-json`))
	require.Error(t, err)
}
