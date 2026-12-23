<?php
// dump() and dd() for pads whose project doesn't have them

function dump(...$values)
{
    foreach ($values as $key => $v) Tinkpad::dumped($v, is_string($key) ? $key : null);
    return count($values) < 2 ? ($values[0] ?? null) : $values;
}

function dd(...$values)
{
    dump(...$values);
    exit(0);
}
