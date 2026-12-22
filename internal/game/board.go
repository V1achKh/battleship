package game

import (
	"math/rand/v2"

	"fleet/internal/protocol"
)

var shipLengths = [...]int{4, 3, 3, 2, 2, 2, 1, 1, 1, 1}

type board struct {
	cells     [protocol.Size][protocol.Size]int
	fired     [protocol.Size][protocol.Size]bool
	remaining [len(shipLengths)]int
	afloat    int
}

type placement struct {
	x, y   int
	dx, dy int
}

func newBoard() board {
	b := board{remaining: shipLengths, afloat: len(shipLengths)}
	if !b.place(0) {
		panic("fleet does not fit on the board")
	}
	return b
}

func (b *board) place(ship int) bool {
	if ship == len(shipLengths) {
		return true
	}
	length := shipLengths[ship]
	var options []placement
	for y := 0; y < protocol.Size; y++ {
		for x := 0; x < protocol.Size; x++ {
			horizontal := placement{x: x, y: y, dx: 1}
			if b.fits(horizontal, length) {
				options = append(options, horizontal)
			}
			vertical := placement{x: x, y: y, dy: 1}
			if length > 1 && b.fits(vertical, length) {
				options = append(options, vertical)
			}
		}
	}
	rand.Shuffle(len(options), func(i, j int) {
		options[i], options[j] = options[j], options[i]
	})
	for _, p := range options {
		b.write(p, length, ship+1)
		if b.place(ship + 1) {
			return true
		}
		b.write(p, length, 0)
	}
	return false
}

func (b *board) fits(p placement, length int) bool {
	endX := p.x + (length-1)*p.dx
	endY := p.y + (length-1)*p.dy
	if endX >= protocol.Size || endY >= protocol.Size {
		return false
	}
	for y := max(0, p.y-1); y <= min(protocol.Size-1, endY+1); y++ {
		for x := max(0, p.x-1); x <= min(protocol.Size-1, endX+1); x++ {
			if b.cells[y][x] != 0 {
				return false
			}
		}
	}
	return true
}

func (b *board) write(p placement, length, ship int) {
	for i := 0; i < length; i++ {
		b.cells[p.y+i*p.dy][p.x+i*p.dx] = ship
	}
}

// fire assumes the coordinates are valid and no shot has landed there.
func (b *board) fire(x, y int) bool {
	b.fired[y][x] = true
	ship := b.cells[y][x]
	if ship == 0 {
		return false
	}
	b.remaining[ship-1]--
	if b.remaining[ship-1] == 0 {
		b.afloat--
	}
	return true
}

func (b *board) rows(own bool) []string {
	rows := make([]string, protocol.Size)
	for y := range rows {
		var row [protocol.Size]byte
		for x := range row {
			ship := b.cells[y][x]
			switch {
			case b.fired[y][x] && ship == 0:
				row[x] = 'o'
			case b.fired[y][x] && b.remaining[ship-1] == 0:
				row[x] = '#'
			case b.fired[y][x]:
				row[x] = 'X'
			case own && ship != 0:
				row[x] = 'S'
			default:
				row[x] = '.'
			}
		}
		rows[y] = string(row[:])
	}
	return rows
}
