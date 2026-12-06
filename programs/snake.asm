; ============================================================================
; GIFT-16 Snake — playable 32x32 snake in GIFT-16 assembly
; ============================================================================
; Design:
;   - HUD (rows 0..4): 3x5 digit font displays 3-digit SCORE (left, yellow)
;     and HIGH score (right, cyan) at row 0.
;   - Arena walls: row y=5, row y=31, col x=0, col x=31 (playable: x=1..30, y=6..30).
;   - Fixed RAM layout:
;       0x800 SCORE       current score (read by UI)
;       0x801 HIGH        high score across restarts (read by UI)
;       0x802 LEN         snake length, max 255 (read by UI)
;       0x803 HEAD_IDX    ring buffer head index (0..255)
;       0x804 TAIL_IDX    ring buffer tail index (0..255)
;       0x805 CUR_DIR     direction of last move (1=up, 2=right, 3=down, 4=left)
;       0x806 NEXT_DIR    buffered next direction from KEY
;       0x807 FOOD_POS    packed y*32+x food coordinate
;       0x808 LAST_FRAME  last observed FRAME counter
;       0x809 TICK_COUNT  frame sub-counter (0..5), moves every 6 frames
;       0x80A GAME_OVER   0=playing, 1=game over
;   - Body ring buffer:
;       0x900..0x9FF      256-entry ring buffer of packed y*32+x coordinates
;   - Controls & pacing:
;       Polls FRAME (0xBF2) every tick and KEY (0xBF0) every frame.
;       Ignores 0 and 180-degree reversals against CUR_DIR.
;       Steps the snake every 6 frames (~10 moves/sec at 60 Hz).
;       Food comes from RAND & 0x3FF, re-rolled if on HUD/wall or occupied cell.
;       Wall or self collision enters game-over screen; KEY=5 (Enter) restarts.
; ============================================================================

.equ SCORE_ADDR  0x800
.equ HIGH_ADDR   0x801
.equ LEN_ADDR    0x802
.equ HEAD_ADDR   0x803
.equ TAIL_ADDR   0x804
.equ CDIR_ADDR   0x805
.equ NDIR_ADDR   0x806
.equ FOOD_ADDR   0x807
.equ FRAME_ADDR  0x808
.equ TICK_ADDR   0x809
.equ OVER_ADDR   0x80A
.equ RING_BASE   0x900

.equ MOVE_FRAMES 6
.equ MAX_LEN     255

; Palette indices (§4.4)
.equ COL_BG      0
.equ COL_HEAD    1          ; white
.equ COL_OVER    2          ; red
.equ COL_FOOD    2          ; red
.equ COL_SCORE   4          ; yellow
.equ COL_BODY    6          ; phosphor
.equ COL_WALL    7          ; teal
.equ COL_HIGH    8          ; cyan

; Initial snake: length 3 at y=18, x=2,3,4 facing right (dir=2)
; y=18 -> 18*32 = 576
.equ INIT_TAIL_P 578        ; (2, 18)
.equ INIT_MID_P  579        ; (3, 18)
.equ INIT_HEAD_P 580        ; (4, 18)

start:
        ldi r0, 0
        st  [HIGH_ADDR], r0

init_game:
        ; Clear all 1024 pixels in VRAM (0xC00..0xFFF)
        ldi r0, COL_BG
        ldi r1, 0
clr_vram:
        st  [r1+VRAM], r0
        inc r1
        cmpi r1, 1024
        jnz clr_vram

        ; Draw top wall (y=5 -> offset 160) and bottom wall (y=31 -> offset 992)
        ldi r0, COL_WALL
        ldi r1, 0
horiz_wall:
        st  [r1+VRAM+160], r0
        st  [r1+VRAM+992], r0
        inc r1
        cmpi r1, 32
        jnz horiz_wall

        ; Draw left (x=0) and right (x=31) walls for y=5..31
        ldi r1, 160
vert_wall:
        st  [r1+VRAM], r0
        st  [r1+VRAM+31], r0
        addi r1, 32
        cmpi r1, 1024
        jc  vert_wall

        ; Reset game state
        ldi r0, 0
        st  [SCORE_ADDR], r0
        st  [TAIL_ADDR], r0
        st  [TICK_ADDR], r0
        st  [OVER_ADDR], r0

        ldi r0, 3
        st  [LEN_ADDR], r0

        ldi r0, 2
        st  [HEAD_ADDR], r0
        st  [CDIR_ADDR], r0
        st  [NDIR_ADDR], r0

        ; Seed initial 3 snake segments into ring buffer and VRAM
        ldi r0, INIT_TAIL_P
        st  [RING_BASE], r0
        ldi r1, COL_BODY
        st  [r0+VRAM], r1

        ldi r0, INIT_MID_P
        st  [RING_BASE+1], r0
        st  [r0+VRAM], r1

        ldi r0, INIT_HEAD_P
        st  [RING_BASE+2], r0
        ldi r1, COL_HEAD
        st  [r0+VRAM], r1

        ; Sync FRAME and drain any buffered KEY press
        ld  r0, [FRAME]
        st  [FRAME_ADDR], r0
        ld  r0, [KEY]

        call draw_hud
        call spawn_food

; ----------------------------------------------------------------------------
; Main 60 Hz frame loop
; ----------------------------------------------------------------------------
wait_frame:
        ld  r0, [FRAME]
        ld  r1, [FRAME_ADDR]
        cmp r0, r1
        jz  wait_frame
        st  [FRAME_ADDR], r0

        ; Poll KEY once per frame
        ld  r0, [KEY]

        ; Check if we are in game-over state
        ld  r1, [OVER_ADDR]
        cmpi r1, 0
        jz  handle_dir
        cmpi r0, 5          ; Enter restarts after game over
        jz  init_game
        jmp wait_frame

handle_dir:
        cmpi r0, 0
        jz  tick_step
        cmpi r0, 5          ; only 1..4 are directions
        jnc tick_step

        ; Reject 180-degree reversal against CUR_DIR
        ld  r1, [CDIR_ADDR]
        cmp r0, r1
        jz  tick_step
        mov r2, r0
        add r2, r1
        cmpi r2, 4          ; 1+3 (up <-> down)
        jz  tick_step
        cmpi r2, 6          ; 2+4 (right <-> left)
        jz  tick_step
        st  [NDIR_ADDR], r0

tick_step:
        ld  r0, [TICK_ADDR]
        inc r0
        cmpi r0, MOVE_FRAMES
        jc  save_tick
        ldi r0, 0
        st  [TICK_ADDR], r0
        jmp step_snake

save_tick:
        st  [TICK_ADDR], r0
        jmp wait_frame

; ----------------------------------------------------------------------------
; Advance snake by 1 cell
; ----------------------------------------------------------------------------
step_snake:
        ld  r0, [NDIR_ADDR]
        st  [CDIR_ADDR], r0     ; commit direction for this move

        ld  r1, [HEAD_ADDR]     ; r1 = head index
        ld  r2, [r1+RING_BASE]  ; r2 = old head packed pos

        mov r3, r2              ; r3 = new head packed pos
        cmpi r0, 1
        jz  dir_up
        cmpi r0, 2
        jz  dir_right
        cmpi r0, 3
        jz  dir_down
        ; dir 4: left
        dec r3
        jmp check_food
dir_up:
        subi r3, 32
        jmp check_food
dir_right:
        inc r3
        jmp check_food
dir_down:
        addi r3, 32

check_food:
        ld  r4, [FOOD_ADDR]
        cmp r3, r4
        jz  ate_food

        ; Not eating: erase tail first (allows chasing tail safely)
        ld  r4, [TAIL_ADDR]
        ld  r5, [r4+RING_BASE]
        ldi r6, COL_BG
        st  [r5+VRAM], r6
        inc r4
        andi r4, 0xFF
        st  [TAIL_ADDR], r4

        ; Check if new head cell is occupied (wall or body)
        ld  r4, [r3+VRAM]
        cmpi r4, 0
        jnz hit_obstacle

        ; Advance head and draw
        ldi r6, COL_BODY
        st  [r2+VRAM], r6
        inc r1
        andi r1, 0xFF
        st  [HEAD_ADDR], r1
        st  [r1+RING_BASE], r3
        ldi r6, COL_HEAD
        st  [r3+VRAM], r6
        jmp wait_frame

ate_food:
        ; Keep tail (snake grows), advance head and draw
        ldi r6, COL_BODY
        st  [r2+VRAM], r6
        inc r1
        andi r1, 0xFF
        st  [HEAD_ADDR], r1
        st  [r1+RING_BASE], r3
        ldi r6, COL_HEAD
        st  [r3+VRAM], r6

        ; Increment SCORE and update HIGH if beaten
        ld  r4, [SCORE_ADDR]
        inc r4
        st  [SCORE_ADDR], r4
        ld  r5, [HIGH_ADDR]
        cmp r5, r4
        jnc skip_high
        st  [HIGH_ADDR], r4
skip_high:
        ld  r4, [LEN_ADDR]
        cmpi r4, MAX_LEN
        jz  skip_len
        inc r4
        st  [LEN_ADDR], r4
skip_len:
        call draw_hud
        call spawn_food
        jmp wait_frame

hit_obstacle:
        ldi r0, 1
        st  [OVER_ADDR], r0
        call draw_gameover
        jmp wait_frame

; ----------------------------------------------------------------------------
; spawn_food: pick RAND & 0x3FF inside playable arena and not on snake body
; ----------------------------------------------------------------------------
spawn_food:
        push r0
        push r1
        push r2
spawn_retry:
        ld  r0, [RAND]
        andi r0, 0x3FF

        mov r1, r0
        andi r1, 31             ; x = r0 & 31
        cmpi r1, 1
        jc  spawn_retry         ; x == 0 (left wall)
        cmpi r1, 31
        jnc spawn_retry         ; x == 31 (right wall)

        mov r1, r0
        shr r1, 5               ; y = r0 >> 5
        cmpi r1, 6
        jc  spawn_retry         ; y <= 5 (HUD or top wall)
        cmpi r1, 31
        jnc spawn_retry         ; y == 31 (bottom wall)

        ld  r2, [r0+VRAM]
        cmpi r2, 0
        jnz spawn_retry         ; cell occupied by snake

        st  [FOOD_ADDR], r0
        ldi r2, COL_FOOD
        st  [r0+VRAM], r2
        pop r2
        pop r1
        pop r0
        ret

; ----------------------------------------------------------------------------
; draw_hud: draw 3-digit SCORE at x=1 (yellow) and HIGH at x=20 (cyan)
; ----------------------------------------------------------------------------
draw_hud:
        push r0
        push r1
        push r2
        ld  r0, [SCORE_ADDR]
        ldi r1, 1
        ldi r2, COL_SCORE
        call draw_num3

        ld  r0, [HIGH_ADDR]
        ldi r1, 20
        ldi r2, COL_HIGH
        call draw_num3
        pop r2
        pop r1
        pop r0
        ret

; draw_num3: r0=value (0..999), r1=left x, r2=colour
draw_num3:
        push r0
        push r1
        push r3
        push r4

        ldi r3, 100
        mov r4, r0
        div r0, r3              ; r0 = hundreds
        mod r4, r3              ; r4 = value % 100
        call draw_digit

        mov r0, r4
        ldi r3, 10
        div r0, r3              ; r0 = tens
        mod r4, r3              ; r4 = ones
        addi r1, 4
        call draw_digit

        mov r0, r4              ; ones
        addi r1, 4
        call draw_digit

        pop r4
        pop r3
        pop r1
        pop r0
        ret

; draw_digit: r0=digit (0..9), r1=x, r2=colour at y=0..4
draw_digit:
        push r0
        push r1
        push r3
        push r4
        push r5
        push r6

        ldi r3, 5
        mul r0, r3              ; r0 = digit * 5
        ldi r3, 0               ; row = 0..4
        mov r4, r1              ; save base x

dd_row:
        mov r5, r3
        shl r5, 5               ; row * 32
        add r5, r4              ; row * 32 + x

        mov r6, r0
        add r6, r3
        ld  r6, [r6+font_table]

        mov r1, r6
        andi r1, 4
        jz  dd_p0_off
        st  [r5+VRAM], r2
        jmp dd_p1
dd_p0_off:
        ldi r1, COL_BG
        st  [r5+VRAM], r1

dd_p1:
        mov r1, r6
        andi r1, 2
        jz  dd_p1_off
        st  [r5+VRAM+1], r2
        jmp dd_p2
dd_p1_off:
        ldi r1, COL_BG
        st  [r5+VRAM+1], r1

dd_p2:
        mov r1, r6
        andi r1, 1
        jz  dd_p2_off
        st  [r5+VRAM+2], r2
        jmp dd_next
dd_p2_off:
        ldi r1, COL_BG
        st  [r5+VRAM+2], r1

dd_next:
        inc r3
        cmpi r3, 5
        jnz dd_row

        pop r6
        pop r5
        pop r4
        pop r3
        pop r1
        pop r0
        ret

; ----------------------------------------------------------------------------
; draw_gameover: paint arena border red and draw red/white banner at center
; ----------------------------------------------------------------------------
draw_gameover:
        push r0
        push r1
        push r2
        push r6

        ; Paint arena walls red
        ldi r0, COL_OVER
        ldi r1, 0
go_horiz:
        st  [r1+VRAM+160], r0
        st  [r1+VRAM+992], r0
        inc r1
        cmpi r1, 32
        jnz go_horiz

        ldi r1, 160
go_vert:
        st  [r1+VRAM], r0
        st  [r1+VRAM+31], r0
        addi r1, 32
        cmpi r1, 1024
        jc  go_vert

        ; Draw centered red banner (x=10..21, y=14..20)
        ldi r1, 14
go_box_y:
        mov r2, r1
        shl r2, 5
        addi r2, 10             ; (10, y)
        ldi r0, 0
go_box_x:
        ldi r6, COL_OVER
        st  [r2+VRAM], r6
        inc r2
        inc r0
        cmpi r0, 12
        jnz go_box_x
        inc r1
        cmpi r1, 21
        jnz go_box_y

        ; Draw white 'X' inside banner (5x5 centered at x=13..17, y=15..19)
        ldi r0, COL_HEAD
        st  [VRAM+493], r0      ; (13, 15)
        st  [VRAM+497], r0      ; (17, 15)
        st  [VRAM+526], r0      ; (14, 16)
        st  [VRAM+528], r0      ; (16, 16)
        st  [VRAM+559], r0      ; (15, 17)
        st  [VRAM+590], r0      ; (14, 18)
        st  [VRAM+592], r0      ; (16, 18)
        st  [VRAM+621], r0      ; (13, 19)
        st  [VRAM+625], r0      ; (17, 19)

        pop r6
        pop r2
        pop r1
        pop r0
        ret

; ----------------------------------------------------------------------------
; 3x5 digit font (0..9), 5 rows per digit, 3 bits per row
; ----------------------------------------------------------------------------
font_table:
        .word 7, 5, 5, 5, 7     ; 0
        .word 2, 6, 2, 2, 7     ; 1
        .word 7, 1, 7, 4, 7     ; 2
        .word 7, 1, 7, 1, 7     ; 3
        .word 5, 5, 7, 1, 1     ; 4
        .word 7, 4, 7, 1, 7     ; 5
        .word 7, 4, 7, 5, 7     ; 6
        .word 7, 1, 1, 1, 1     ; 7
        .word 7, 5, 7, 5, 7     ; 8
        .word 7, 5, 7, 1, 7     ; 9
