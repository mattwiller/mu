package mu_test

import (
	"testing"

	"github.com/mattwiller/mu"
	"gotest.tools/v3/assert"
)

func TestDimensionless(t *testing.T) {
	dim := mu.Dimension{}
	assert.Assert(t, dim.IsDimensionless(), "empty Dimension represents dimensionless unit")

	for _, b := range []mu.BaseDimension{
		mu.Length, mu.Time, mu.Mass, mu.PlaneAngle, mu.Temperature, mu.ElectricCharge, mu.LuminousIntensity,
	} {
		assert.Equal(t, 0, dim.Exp(b))
	}
}
