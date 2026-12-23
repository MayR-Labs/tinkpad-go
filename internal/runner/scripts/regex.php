<?php
// Tries a pattern for Tinkpad's regex playground: JSON in, JSON out. Places
// are in bytes.

error_reporting(E_ALL);
$in = json_decode(stream_get_contents(STDIN), true);
$out = ['matches' => [], 'more' => false, 'error' => '', 'ms' => 0];
$wrong = '';
set_error_handler(function ($type, $message) use (&$wrong) {
    $wrong = $wrong !== '' ? $wrong : preg_replace('/^preg_\w+\(\): (Compilation failed: )?/', '', $message);
    return true;
});
$failed = function () use (&$wrong) {
    $names = [PREG_INTERNAL_ERROR => 'internal error', PREG_BACKTRACK_LIMIT_ERROR => 'it backtracks more than PHP allows (pcre.backtrack_limit)', PREG_RECURSION_LIMIT_ERROR => 'it goes deeper than PHP allows (pcre.recursion_limit)', PREG_BAD_UTF8_ERROR => 'the text is not valid UTF-8', PREG_BAD_UTF8_OFFSET_ERROR => 'it stops inside a character', PREG_JIT_STACKLIMIT_ERROR => 'it needs more memory than PHP allows'];
    return $wrong !== '' ? $wrong : ($names[preg_last_error()] ?? 'it failed');
};

// A delimiter nobody writes, so none has to be escaped in the pattern
$pattern = "\x01" . $in['pattern'] . "\x01" . $in['flags'];
$began = microtime(true);
$count = strpos($in['pattern'], "\x01") !== false ? false : preg_match_all($pattern, $in['text'], $found, PREG_SET_ORDER | PREG_OFFSET_CAPTURE);
$out['ms'] = round((microtime(true) - $began) * 1000, 3);
if ($count === false) {
    $out['error'] = $failed();
} else {
    $out['more'] = $count > 1000;
    // Groups at the end that aren't in a match are left out of it
    $all = [];
    foreach ($found as $match) {
        foreach (array_keys($match) as $key) {
            $all[$key] = true;
        }
    }
    foreach (array_slice($found, 0, 1000) as $match) {
        $groups = [];
        $name = '';
        foreach (array_keys($all) as $key) {
            if (is_string($key)) {
                $name = $key;
                continue;
            }
            $g = $match[$key] ?? ['', -1];
            $groups[$key] = ['name' => $name, 'from' => $g[1], 'to' => $g[1] < 0 ? -1 : $g[1] + strlen((string) $g[0])];
            $name = '';
        }
        ksort($groups);
        $out['matches'][] = array_values($groups);
    }
    if ($in['replace'] !== null) {
        $replaced = preg_replace($pattern, $in['replace'], $in['text']);
        if ($replaced === null) {
            $out['error'] = $failed();
        } else {
            $out['replaced'] = $replaced;
        }
    }
}
echo "\x1eTP", json_encode($out, JSON_UNESCAPED_UNICODE | JSON_INVALID_UTF8_SUBSTITUTE);
