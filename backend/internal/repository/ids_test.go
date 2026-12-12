package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"flux/internal/models"
)

func TestSameIDSet(t *testing.T) {
	seasons := []models.Season{{ID: 1}, {ID: 2}}
	id := func(season models.Season) uint { return season.ID }

	assert.True(t, sameIDSet(seasons, id, []uint{2, 1}), "порядок не важен")
	assert.False(t, sameIDSet(seasons, id, []uint{1}), "не полный список")
	assert.False(t, sameIDSet(seasons, id, []uint{1, 3}), "чужой id")
	assert.False(t, sameIDSet(seasons, id, []uint{1, 1}), "повтор вместо второго")
	assert.True(t, sameIDSet([]models.Season{}, id, nil), "пустой набор")
}
