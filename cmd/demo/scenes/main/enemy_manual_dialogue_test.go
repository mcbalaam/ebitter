package mainscene

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
)

func TestEnemyManualFragmentsRequireZBeforeAttack(t *testing.T) {
	s := cutsceneTestScene(t)
	s.battle.Phase = democomponents.BattlePhaseEnemyTurn
	s.battle.Turn = 1
	s.enemies = []*democomponents.EnemyController{{Lines: []string{"aa$waa$w"}}}
	s.updateDialogue(0)
	for phrase := range 2 {
		s.input.justPress = map[ebiten.Key]bool{ebiten.KeyX: true}
		s.updateDialogue(0)
		clear(s.input.justPress)
		s.updateDialogue(10 * time.Second)
		if !s.Dialog.Active() || !s.Dialog.RevealedAll() || s.battle.Phase != democomponents.BattlePhaseEnemyTurn {
			t.Fatal("X and elapsed time must not advance a manual enemy phrase into the attack")
		}
		s.input.justPress[ebiten.KeyZ] = true
		s.updateDialogue(0)
		if phrase == 0 && (!s.Dialog.Active() || s.Dialog.RevealedAll() || s.battle.Phase != democomponents.BattlePhaseEnemyTurn) {
			t.Fatal("the first Z must open the next phrase in the same enemy turn")
		}
	}
	if s.Dialog.Active() || s.enemyDialoguePending || s.battle.Phase != democomponents.BattlePhaseAttack {
		t.Fatal("only confirmation of the last phrase may start the enemy attack")
	}
}
