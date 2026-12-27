# Room Booking

- **Version:** 3
- **State:** iterating
- **Date:** 2026-09-28
- **Owner:** Ana Example, head of member services, Example Library

Terms:

- **Member.** A person with a card of the library that has not expired.
- **Librarian.** A person of the staff of one branch.
- **Check-in.** The moment a member confirms at the door that they arrived.
- **Closing.** Hours or days in which a room cannot be booked.

## Problem

Members book study rooms by phone and on paper, one branch at a time. Two people get the same room about 30 times a month, and 4 of 10 bookings end with nobody in the room. Librarians spend 40 hours a month answering calls about rooms.

## Goals

- **O1.** Members book a room without calling the library.
- **O2.** A room that nobody uses is free again within minutes.
- **O3.** Librarians close a room and everyone affected learns it the same day.

## Non-goals

- Paying for a room or for a fine.
- Booking computers, projectors or books.
- Rooms of other libraries of the network.
- A calendar shared with the member's own calendar.

## User stories

- **H1.** As a member, I want to find a free room by date and size and book it, so that I do not call the library. Rules: R1, R2, R3, R4, R5.
- **H2.** As a member, I want to move or cancel a booking, so that someone else can use the room. Rules: R6, R7, R19.
- **H3.** As a member, I want to check in at the door, so that I keep my room. Rules: R11, R12, R13.
- **H4.** As a librarian, I want to close a room with its reason, so that nobody arrives to a locked door. Rules: R16, R17.
- **H5.** As a librarian, I want to see how each room is used, so that I can decide the opening hours. Rules: R23, R24.

## Requirements

### R1 · P0 · decided

Only a member can book a room. Someone without a card, or with an expired one, sees which rooms are free and how to renew the card.

- Source: Ana, 2026-09-02
- Verdict: new

### R2 · P0 · decided

A booking lasts 30 minutes, 1 hour or 2 hours.

- Source: Ana, 2026-09-02
- Verdict: new

### R3 · P0 · decided

A member holds at most 2 bookings that have not started. A third one is refused, and the message names the two.

- Source: Ana, 2026-09-02
- Verdict: new

### R4 · P0 · decided

Two bookings never share a room at the same time. When two members confirm the same one, the second sees the rooms that are still free at that hour.

- Source: Ana, 2026-09-02
- Verdict: contradicts; today the paper list accepts both

### R5 · P1 · decided

A member can book up to 14 days ahead.

- Source: Ana, 2026-09-16, in place of R8
- Verdict: new

### R6 · P1 · assumption

A member can move a booking until it starts. The booking keeps its place until the new time is confirmed.

- Source: the writer, 2026-09-16
- Verdict: new

### R7 · P1 · decided

A member can cancel a booking until it starts, and the room is free at that moment.

- Source: Ana, 2026-09-02
- Verdict: new

### R8 · P1 · cancelled in version 2, replaced by R5

A member can book up to 30 days ahead.

- Source: Ana, 2026-09-02
- Verdict: not checked

### R9 · P2 · to decide (Ana answers)

A school books several rooms in one step.

- Source: the branch of the center, 2026-09-10
- Verdict: not checked

### R10 · P0 · decided

The tablet at the door says whether the room is free, taken or closed, and until what time.

- Source: Ana, 2026-09-02
- Verdict: new

### R11 · P0 · decided

The member checks in at the tablet with the code of the booking, from 10 minutes before it starts to 15 minutes after.

- Source: Ana, 2026-09-16
- Verdict: new

### R12 · P0 · decided

A booking without a check-in is released 15 minutes after it starts, and other members can book the time that is left.

- Source: Ana, 2026-09-16
- Verdict: new

### R13 · P1 · decided

A member without a phone checks in with their card at the front desk.

- Source: the branch of the center, 2026-09-10
- Verdict: new

### R14 · P1 · assumption

The tablet shows the first name of the member and one letter, never the full name.

- Source: the writer, 2026-09-16
- Verdict: not checked

### R15 · P1 · decided

Without a connection, the tablet keeps the list of the day and says at what time it was last updated.

- Source: Ana, 2026-09-28
- Verdict: new

### R16 · P1 · decided

A librarian closes a room of their branch for hours or days, with a reason that members see.

- Source: Ana, 2026-09-02
- Verdict: exists

### R17 · P0 · decided

A closing cancels the bookings it covers, and each member receives a notice with the reason.

- Source: Ana, 2026-09-02
- Verdict: contradicts; today the branch calls each person

### R18 · P2 · to decide (Luis answers)

The tablet plays a sound 5 minutes before a booking ends.

- Source: the branch of the north, 2026-09-10
- Verdict: not checked

### R19 · P0 · decided

The member receives a mail when they book, move or cancel.

- Source: Ana, 2026-09-02
- Verdict: blocked; the library's mail account does not allow it yet

### R20 · P1 · decided

The member receives a reminder 1 hour before the booking starts: on the phone, or by mail when the phone does not accept notices.

- Source: Ana, 2026-09-28, in place of R25
- Verdict: new

### R21 · P1 · assumption

Each notice reaches the member once, even when the service restarts.

- Source: the writer, 2026-09-28
- Verdict: not checked

### R22 · P1 · to decide (Ana answers)

An answer to a notice reaches the front desk of the branch.

- Source: the branch of the center, 2026-09-10
- Verdict: not checked

### R23 · P2 · decided

A librarian downloads the hours booked and the hours used of each room, by month.

- Source: Ana, 2026-09-16
- Verdict: new

### R24 · P2 · decided

A booking counts as an absence when nobody checked in and the room was open.

- Source: Ana, 2026-09-16
- Verdict: new

### R25 · P1 · cancelled in version 3, replaced by R20

The member receives a reminder by text message 1 hour before the booking starts.

- Source: Ana, 2026-09-16
- Verdict: not checked

## Acceptance criteria

- **C1.** A person with an expired card sees the free rooms, cannot confirm one, and reads how to renew the card (R1).
- **C2.** The booking offers 30 minutes, 1 hour and 2 hours, and no other length (R2).
- **C3.** With 2 bookings open, a third one is refused and the message names both (R3).
- **C4.** Two phones confirm the same room at once: one keeps it and the other sees the rooms that are left (R4).
- **C5.** The calendar opens 14 days and refuses day 15 (R5).
- **C6.** Moving a booking to a taken time leaves the first one as it was (R6).
- **C7.** A cancelled booking appears free on another phone at once (R7).
- **C8.** The tablet changes to taken when a booking starts, and says until what time (R10).
- **C9.** The code works from 10 minutes before to 15 minutes after, and is refused outside that time (R11).
- **C10.** Nobody checks in: at minute 15 the room is free on the tablet and in the app (R12).
- **C11.** The front desk checks in a member with only their card (R13).
- **C12.** From the hall, nobody can read a last name on the tablet (R14).
- **C13.** With the network off, the tablet keeps its list and shows the time of the last update (R15).
- **C14.** A librarian closes a room for tomorrow; its two bookings are cancelled and both members read the reason (R16, R17).
- **C15.** Booking, moving and cancelling send one mail each (R19, R21).
- **C16.** A phone that refuses notices gets the reminder by mail (R20).
- **C17.** An answer to a notice appears where the front desk reads its mail (R22).

## Success metrics

| Goal | Measure | Today | Target |
| --- | --- | --- | --- |
| O1 | Bookings made without a call | 0 of 1,200 a month | 900 of 1,200 a month |
| O2 | Rooms booked and empty | 4 of 10 | 1 of 10 |
| O3 | Members told of a closing the same day | not measured | Open question Q3 |

## Open questions

- **Q1. Can a school book several rooms in one step?** Answers: Ana. Holds back: R9.
- **Q2. Who reads the answers to a notice, and until what hour?** Answers: Ana. Holds back: R22.
- **Q3. How many members must learn of a closing the same day?** Answers: Ana. It holds back no rule.
- **Q4. Does a sound at the door bother the reading room?** Answers: Luis. Holds back: R18.

## Version history

- **Version 3 · 2026-09-28 · iterating**
  - Added: R15, R20, R21.
  - Cancelled: R25, because a text message costs money and half of the members read their mail; R20 replaces it.
- **Version 2 · 2026-09-16 · iterating**
  - Added: R5, R6, R11, R12, R14, R23, R24, R25.
  - Decided: R12, by Ana: 15 minutes, not 10.
  - Cancelled: R8, because with 30 days half of the bookings were never used; R5 replaces it.
- **Version 1 · 2026-09-10 · draft**
  - Added: R1 to R4, R7 to R10, R13, R16 to R19, R22.
