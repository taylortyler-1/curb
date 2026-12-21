# Curb

curb is a lightweight Go CLI that keeps AI coding agents from driving
off your architecture's rails. Define your layer boundaries and 
`fix_hint` instructions in `curb.yaml`, and curb flags violations
using go/parser and produces an agent-ready `Fix:` output on 
stderr. Built for Stop hooks today and pre-commit or CI gates
alongside them.