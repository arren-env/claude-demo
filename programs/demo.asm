; GIFT-16 Demo: animated diagonal phosphor/rainbow gradient.
; Exercises code fetch, RAM read/write, stack call/ret, I/O (FRAME, RAND), and full 32x32 VRAM.
; R0 holds the frame/phase counter.

        ldi r0, 0           ; R0 = frame counter
        ld  r5, [FRAME]     ; initial FRAME value
        st  [0x810], r5     ; save in RAM

main_loop:
        ; Publish counters in the HUD RAM slots (0x800..0x802)
        st  [0x800], r0
        st  [0x801], r0
        ldi r6, 16
        st  [0x802], r6

        ; Fill all 1024 pixels of 32x32 VRAM (0xC00..0xFFF)
        ldi r3, 0           ; pixel offset 0..1023
        ldi r2, 0           ; y = 0..31

row_loop:
        ldi r1, 0           ; x = 0..31

col_loop:
        mov r4, r1          ; x
        add r4, r2          ; x + y
        add r4, r0          ; x + y + R0
        shr r4, 1           ; smooth 2px bands
        andi r4, 0x0F       ; 16-colour palette index

        st  [r3+VRAM], r4   ; VRAM[y*32+x] = colour
        inc r3
        inc r1
        cmpi r1, 32
        jnz col_loop

        inc r2
        cmpi r2, 32
        jnz row_loop

        call bump_counter

wait_frame:
        ld  r6, [FRAME]
        ld  r5, [0x810]
        cmp r6, r5
        jz  wait_frame
        st  [0x810], r6
        jmp main_loop

bump_counter:
        push r6
        ld   r6, [RAND]     ; exercise RAND I/O read heat
        st   [0x811], r6    ; exercise RAM write heat
        inc  r0
        pop  r6
        ret
