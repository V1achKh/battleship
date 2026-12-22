package game

import (
	"testing"

	"fleet/internal/protocol"
)

func TestGeneratedFleets(t *testing.T) {
	for range 32 {
		b := newBoard()
		var count [len(shipLengths)]int
		for y, row := range b.cells {
			for x, ship := range row {
				if ship == 0 {
					continue
				}
				count[ship-1]++
				for nearY := max(0, y-1); nearY <= min(protocol.Size-1, y+1); nearY++ {
					for nearX := max(0, x-1); nearX <= min(protocol.Size-1, x+1); nearX++ {
						if neighbor := b.cells[nearY][nearX]; neighbor != 0 && neighbor != ship {
							t.Fatalf("ships %d and %d touch at (%d,%d) and (%d,%d)", ship, neighbor, x, y, nearX, nearY)
						}
					}
				}
			}
		}
		if count != shipLengths {
			t.Fatalf("ship lengths = %v, want %v", count, shipLengths)
		}
	}
}

func TestBoardViews(t *testing.T) {
	var b board
	b.write(placement{x: 1, y: 1, dx: 1}, 2, 1)
	b.remaining[0], b.afloat = 2, 1
	if b.rows(true)[1][1] != 'S' || b.rows(false)[1][1] != '.' {
		t.Fatal("an intact ship should only be visible to its owner")
	}
	if b.fire(0, 0) || b.rows(false)[0][0] != 'o' {
		t.Fatal("a miss should be marked on the board")
	}
	if !b.fire(1, 1) || b.rows(false)[1][1] != 'X' || b.afloat != 1 {
		t.Fatal("a partial hit should leave the ship afloat")
	}
	if !b.fire(2, 1) || b.rows(false)[1][1:3] != "##" || b.afloat != 0 {
		t.Fatal("the last hit should mark the entire ship as sunk")
	}
}
