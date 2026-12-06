; Blockfall for GIFT-16
; Left/right move, up rotates, down drops one cell, Enter hard drops or restarts.
; Clear a full row to score a point. A red frame means the spawn is blocked.

.equ WIDTH 12
.equ HEIGHT 20
.equ BOARD VRAM+202       ; interior starts at screen column 10, row 6
.equ RIM BOARD-33
.equ BOTTOM_RIM RIM+672   ; (HEIGHT+1)*32 from the top rim
.equ LAST_ROW 608         ; (HEIGHT-1)*32 from BOARD
.equ GRAVITY 24           ; frames per fall
.equ SCORE 0x800
.equ HIGH 0x801
.equ X 0x810
.equ Y 0x811
.equ TURN 0x812
.equ FAMILY 0x813         ; shape table offset, four rotations per family
.equ COLOR 0x814
.equ TRIAL_X 0x815
.equ TRIAL_Y 0x816
.equ TRIAL_TURN 0x817
.equ LAST_FRAME 0x818
.equ FALL_CLOCK 0x819

restart:
    ldi r0, 14
    call draw_rim
    ldi r0, 0
    st [SCORE], r0
    ldi r1, 0
clear_board_row:
    mov r2, r1
    addi r2, WIDTH
    mov r3, r1
clear_board_cell:
    st [r3+BOARD], r0
    inc r3
    cmp r3, r2
    jc clear_board_cell
    addi r1, 32
    cmpi r1, 640
    jc clear_board_row

spawn:
    ldi r0, 5
    st [X], r0
    st [TRIAL_X], r0
    ldi r0, 0
    st [Y], r0
    st [TURN], r0
    st [TRIAL_Y], r0
    st [TRIAL_TURN], r0
    st [FALL_CLOCK], r0
    ld r0, [RAND]
    andi r0, 3
    mov r1, r0
    addi r0, 7
    st [COLOR], r0
    shl r1, 2
    st [FAMILY], r1
    ldi r3, 1
    call piece
    cmpi r0, 0
    jnz game_over
    call draw_active
    ld r0, [FRAME]
    st [LAST_FRAME], r0

play:
    call next_frame
    ld r0, [KEY]
    mov r7, r0
    ld r0, [FALL_CLOCK]
    inc r0
    st [FALL_CLOCK], r0
    cmpi r7, 0
    jnz take_input
    cmpi r0, GRAVITY
    jc play
    jmp gravity
take_input:
    push r7
    call erase_active
    pop r7
    cmpi r7, 5
    jz hard_drop
    cmpi r7, 3
    jz fall
    ldi r0, 0
    ldi r1, 0
    ldi r2, 0
    cmpi r7, 1
    jz rotate
    cmpi r7, 4
    jz move_left
    cmpi r7, 2
    jnz moved
    inc r0
    jmp move
move_left:
    dec r0
    jmp move
rotate:
    inc r2
move:
    call try_move
moved:
    ld r0, [FALL_CLOCK]
    cmpi r0, GRAVITY
    jnc fall
    jmp redraw
gravity:
    call erase_active
fall:
    ldi r0, 0
    st [FALL_CLOCK], r0
    ldi r1, 1
    ldi r2, 0
    call try_move
    cmpi r0, 0
    jnz lock_piece
redraw:
    call draw_active
    jmp play
hard_drop:
    ldi r0, 0
    ldi r1, 1
    ldi r2, 0
    call try_move
    cmpi r0, 0
    jz hard_drop
lock_piece:
    call draw_active
    call clear_lines
    jmp spawn

game_over:
    ldi r0, 2
    call draw_rim
wait_restart:
    call next_frame
    ld r0, [KEY]
    cmpi r0, 5
    jnz wait_restart
    jmp restart

next_frame:
    ld r0, [LAST_FRAME]
wait_frame:
    ld r1, [FRAME]
    cmp r0, r1
    jz wait_frame
    st [LAST_FRAME], r1
    ret

; Test the candidate at the given offsets. Commit only if all tiles fit.
; r0 = dx, r1 = dy, r2 = rotation increment. Returns r0 = 1 if blocked.
try_move:
    ld r3, [X]
    add r0, r3
    st [TRIAL_X], r0
    ld r3, [Y]
    add r1, r3
    st [TRIAL_Y], r1
    ld r3, [TURN]
    add r2, r3
    andi r2, 3
    st [TRIAL_TURN], r2
    ldi r3, 1
    call piece
    cmpi r0, 0
    jnz move_done
    ld r1, [TRIAL_X]
    st [X], r1
    ld r1, [TRIAL_Y]
    st [Y], r1
    ld r1, [TRIAL_TURN]
    st [TURN], r1
move_done:
    ret

erase_active:
    ldi r3, 0
    jmp paint_active
draw_active:
    ld r3, [COLOR]
paint_active:
    ld r0, [X]
    st [TRIAL_X], r0
    ld r0, [Y]
    st [TRIAL_Y], r0
    ld r0, [TURN]
    st [TRIAL_TURN], r0
    jmp piece

; Visit all three cells. r3 = 0 erase, 1 test, 7–10 paint.
; Each nibble in a shape word is two x bits and two y bits, X in the low bits.
piece:
    ld r0, [TRIAL_X]
    cmpi r0, WIDTH
    jnc blocked
    ld r1, [TRIAL_Y]
    cmpi r1, HEIGHT
    jnc blocked
    ld r2, [FAMILY]
    ld r5, [TRIAL_TURN]
    add r2, r5
    ld r2, [r2+shapes]
    ldi r4, 3
piece_cell:
    mov r6, r2
    andi r6, 3
    add r6, r0
    cmpi r6, WIDTH
    jnc blocked
    mov r7, r2
    shr r7, 2
    andi r7, 3
    add r7, r1
    cmpi r7, HEIGHT
    jnc blocked
    shl r7, 5
    add r7, r6
    cmpi r3, 1
    jz test_cell
    st [r7+BOARD], r3
    jmp next_cell
test_cell:
    ld r5, [r7+BOARD]
    cmpi r5, 0
    jnz blocked
next_cell:
    shr r2, 4
    dec r4
    jnz piece_cell
    ldi r0, 0
    ret
blocked:
    ldi r0, 1
    ret

; Scan from the floor. After each clear, test the same row again.
clear_lines:
    ldi r0, LAST_ROW
scan_row:
    ldi r1, 0
scan_cell:
    mov r2, r0
    add r2, r1
    ld r3, [r2+BOARD]
    cmpi r3, 0
    jz row_above
    inc r1
    cmpi r1, WIDTH
    jc scan_cell
    mov r4, r0
shift_row:
    ldi r1, 0
shift_cell:
    mov r2, r4
    add r2, r1
    ldi r3, 0
    cmpi r4, 0
    jz put_cell
    ld r3, [r2+BOARD-32]
put_cell:
    st [r2+BOARD], r3
    inc r1
    cmpi r1, WIDTH
    jc shift_cell
    subi r4, 32
    jnc shift_row
    ld r1, [SCORE]
    inc r1
    st [SCORE], r1
    ld r2, [HIGH]
    cmp r1, r2
    jc scan_row
    st [HIGH], r1
    jmp scan_row
row_above:
    subi r0, 32
    jnc scan_row
    ret

; Paint just the frame with r0, preserving the board on game over.
draw_rim:
    ldi r1, 0
rim_horizontal:
    st [r1+RIM], r0
    st [r1+BOTTOM_RIM], r0
    inc r1
    cmpi r1, WIDTH+2
    jc rim_horizontal
    ldi r1, 0
rim_vertical:
    st [r1+BOARD-1], r0
    st [r1+BOARD+WIDTH], r0
    addi r1, 32
    cmpi r1, 640
    jc rim_vertical
    ret

shapes:
    .word 0x210, 0x840, 0x210, 0x840 ; bar
    .word 0x410, 0x510, 0x541, 0x540 ; elbow
    .word 0xA50, 0x852, 0xA50, 0x852 ; diagonal
    .word 0x520, 0x941, 0x641, 0x850 ; fork
