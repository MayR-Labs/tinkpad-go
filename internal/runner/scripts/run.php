<?php
// Runs a Tinkpad pad: php run.php <pad> <mark> <project folder> <kind>
// Everything lives in one class, so the pad's own names stay free.

final class Tinkpad
{
    private const DEEP = 6;
    private const WIDE = 100;
    private const LONG = 20000;

    public static $pad;
    public static $mark;
    public static $root;
    public static $kind;
    public static $shows = false; // the pad's last line is a value
    public static $finished = false;
    public static $booting = false; // the project is starting, the pad hasn't run yet
    private static $left = 0;
    private static $out;

    public static function send(array $report): void
    {
        $json = json_encode($report, JSON_INVALID_UTF8_SUBSTITUTE | JSON_PARTIAL_OUTPUT_ON_ERROR | JSON_UNESCAPED_SLASHES);
        flush();
        self::$out = self::$out ?: fopen('php://stdout', 'w');
        fwrite(self::$out, "\x1eTP" . self::$mark . $json . "\n");
        fflush(self::$out);
    }

    // ---------- values ----------

    public static function value($v, ?string $label = null, ?int $line = null): void
    {
        self::$left = 5000;
        self::send(array_filter(['t' => 'value', 'value' => self::node($v, 0, []), 'label' => $label, 'line' => $line], function ($x) { return $x !== null; }));
    }

    private static function text(string $s, string $k, ?string $class = null): array
    {
        if ($k === 'str' && !preg_match('//u', $s)) {
            $class = 'binary, ' . strlen($s) . ' bytes';
            $s = bin2hex(substr($s, 0, 1000));
            $k = 'obj';
        }
        $node = ['k' => $k, 'v' => $s];
        if (strlen($s) > self::LONG) {
            $node['v'] = preg_replace('/[\xC0-\xFF][\x80-\xBF]*$/', '', substr($s, 0, self::LONG));
            $node['m'] = true;
        }
        if ($class !== null) $node['c'] = $class;
        return $node;
    }

    private static function items(array $node, iterable $items, int $size, int $deep, array $above): array
    {
        $node['n'] = $size;
        $node['i'] = [];
        if ($deep >= self::DEEP) {
            if ($size) $node['m'] = true;
            return $node;
        }
        foreach ($items as $key => $value) {
            if (count($node['i']) >= self::WIDE || self::$left <= 0) {
                $node['m'] = true;
                break;
            }
            $node['i'][] = [$key, self::node($value, $deep + 1, $above)];
        }
        return $node;
    }

    private static function isList(array $a): bool
    {
        $i = 0;
        foreach ($a as $k => $_) if ($k !== $i++) return false;
        return true;
    }

    private static function node($v, int $deep, array $above): array
    {
        self::$left--;
        if ($v === null) return ['k' => 'nil', 'v' => 'null'];
        if (is_bool($v)) return ['k' => 'bool', 'v' => $v ? 'true' : 'false'];
        if (is_int($v)) return ['k' => 'num', 'v' => (string) $v];
        if (is_float($v)) return ['k' => 'num', 'v' => var_export($v, true)];
        if (is_string($v)) return self::text($v, 'str');
        if (is_array($v)) return self::items(['k' => self::isList($v) ? 'list' : 'map'], $v, count($v), $deep, $above);
        if (!is_object($v)) return ['k' => 'obj', 'v' => gettype($v)];

        $class = get_class($v);
        if (strpos($class, 'class@anonymous') === 0) $class = 'class@anonymous';
        $id = spl_object_id($v);
        if (isset($above[$id])) return ['k' => 'cut', 'v' => 'the same ' . $class . ' again'];
        $above[$id] = true;
        try {
            if ($v instanceof \Closure) return ['k' => 'func', 'v' => 'Closure'];
            if ($v instanceof \UnitEnum) return ['k' => 'obj', 'c' => $class, 'v' => $v->name . ($v instanceof \BackedEnum ? ' = ' . var_export($v->value, true) : '')];
            if ($v instanceof \DateTimeInterface) return ['k' => 'obj', 'c' => $class, 'v' => $v->format('Y-m-d H:i:s.u P')];
            if ($v instanceof \DateTimeZone) return ['k' => 'obj', 'c' => $class, 'v' => $v->getName()];
            if ($v instanceof \Throwable) return ['k' => 'obj', 'c' => $class, 'v' => $v->getMessage()];
            if ($v instanceof \Generator) return ['k' => 'obj', 'c' => $class, 'v' => 'not read, because it can be read only once'];
            if ($v instanceof \Illuminate\Database\Eloquent\Model) {
                $all = $v->getAttributes() + array_map(function ($r) { return $r; }, $v->getRelations());
                return self::items(['k' => 'obj', 'c' => $class], $all, count($all), $deep, $above);
            }
            if ($v instanceof \Illuminate\Support\Enumerable && !$v instanceof \Illuminate\Support\LazyCollection) {
                $all = $v->all();
                return self::items(['k' => self::isList($all) ? 'list' : 'map', 'c' => $class], $all, count($all), $deep, $above);
            }
            if ($v instanceof \Illuminate\Database\Eloquent\Builder || $v instanceof \Illuminate\Database\Query\Builder || $v instanceof \Illuminate\Database\Eloquent\Relations\Relation) {
                return self::text($v->toSql(), 'obj', $class);
            }
            if ($v instanceof \Illuminate\Support\Stringable) return self::text((string) $v, 'obj', $class);
            if ($v instanceof \ArrayObject || $v instanceof \ArrayIterator || $v instanceof \SplFixedArray) {
                return self::items(['k' => 'list', 'c' => $class], $v, count($v), $deep, $above);
            }
            $all = [];
            foreach ((array) $v as $name => $value) {
                $at = strrpos((string) $name, "\0");
                $all[$at === false ? $name : substr($name, $at + 1)] = $value;
            }
            if (!$all && method_exists($v, '__toString')) return self::text((string) $v, 'obj', $class);
            return self::items(['k' => 'obj', 'c' => $class], $all, count($all), $deep, $above);
        } catch (\Throwable $e) {
            return ['k' => 'obj', 'c' => $class, 'v' => "can't be shown: " . $e->getMessage()];
        }
    }

    // ---------- errors ----------

    public static function error(\Throwable $e): void
    {
        // code that doesn't parse is found out here, not in the pad
        $file = $e instanceof \ParseError && in_array($e->getFile(), ['', __FILE__], true) ? self::$pad : $e->getFile();
        $frames = [self::frame($file, $e->getLine(), '')];
        foreach ($e->getTrace() as $t) {
            $fn = ($t['class'] ?? '') . ($t['type'] ?? '') . $t['function'];
            $frames[count($frames) - 1]['fn'] = in_array($fn, ['require', 'include'], true) ? '' : $fn;
            $frames[] = self::frame($t['file'] ?? '', $t['line'] ?? 0, '');
        }
        $frames = array_values(array_filter($frames, function ($f) { return $f['file'] !== '' && $f['file'] !== __FILE__; }));
        $report = ['t' => 'error', 'type' => get_class($e), 'message' => self::text($e->getMessage(), 'obj')['v'], 'trace' => array_slice($frames, 0, 60)];
        if ($e->getPrevious()) $report['cause'] = get_class($e->getPrevious()) . ': ' . $e->getPrevious()->getMessage();
        self::send($report);
    }

    private static function frame(string $file, int $line, string $fn): array
    {
        $pad = $file === self::$pad;
        return ['file' => $pad ? 'pad.php' : $file, 'line' => $line, 'fn' => $fn, 'pad' => $pad];
    }

    private static function words(int $level): string
    {
        $names = [E_WARNING => 'Warning', E_NOTICE => 'Notice', E_DEPRECATED => 'Deprecated', E_USER_WARNING => 'Warning', E_USER_NOTICE => 'Notice', E_USER_DEPRECATED => 'Deprecated', E_RECOVERABLE_ERROR => 'Error', E_COMPILE_WARNING => 'Warning', E_CORE_WARNING => 'Warning'];
        return $names[$level] ?? 'Fatal error';
    }

    public static function problem(int $level, string $message, string $file, int $line): bool
    {
        if (!(error_reporting() & $level)) return false;
        // What is out of date in the project's packages and config isn't about the pad
        if (self::$booting && ($level & (E_DEPRECATED | E_USER_DEPRECATED))) return true;
        self::send(['t' => 'error', 'mild' => true, 'type' => self::words($level), 'message' => $message, 'trace' => [self::frame($file, $line, '')]]);
        return true;
    }

    public static function last(): void
    {
        $e = error_get_last();
        if (self::$finished || !$e || !($e['type'] & (E_ERROR | E_PARSE | E_CORE_ERROR | E_COMPILE_ERROR | E_USER_ERROR | E_RECOVERABLE_ERROR))) return;
        if (strpos($e['message'], 'Uncaught ') === 0) return; // reported already
        self::send(['t' => 'error', 'type' => self::words($e['type']), 'message' => $e['message'], 'trace' => [self::frame($e['file'], $e['line'], '')]]);
    }

    // ---------- the pad ----------

    /** What a statement starts with when it has no value */
    private const PLAIN = [T_ECHO, T_IF, T_FOR, T_FOREACH, T_WHILE, T_DO, T_SWITCH, T_TRY, T_CLASS, T_INTERFACE, T_TRAIT, T_ABSTRACT, T_FINAL, T_RETURN, T_USE, T_NAMESPACE, T_CONST, T_UNSET, T_GLOBAL, T_DECLARE, T_GOTO, T_BREAK, T_CONTINUE, T_THROW, T_INLINE_HTML, T_REQUIRE, T_REQUIRE_ONCE, T_INCLUDE, T_INCLUDE_ONCE, T_EXIT, T_HALT_COMPILER, T_OPEN_TAG_WITH_ECHO];
    /** Statements that end with a block */
    private const BLOCKS = [T_IF, T_FOR, T_FOREACH, T_WHILE, T_SWITCH, T_TRY, T_CLASS, T_INTERFACE, T_TRAIT, T_ABSTRACT, T_FINAL, T_NAMESPACE, T_DECLARE, T_DO];
    private const GOES_ON = [T_ELSE, T_ELSEIF, T_CATCH, T_FINALLY];

    /** prepare makes the last statement return its value, when it has one */
    public static function prepare(string $code): string
    {
        if (!preg_match('/^\s*<\?(php|=)/i', $code)) $code = '<?php ' . $code;
        $code = rtrim($code);
        if (!function_exists('token_get_all')) return $code;
        try {
            token_get_all($code, TOKEN_PARSE);
        } catch (\ParseError $first) {
            // The last semicolon may be missing. After a comment it needs a line of its own.
            try {
                token_get_all($code . "\n;", TOKEN_PARSE);
            } catch (\ParseError $e) {
                throw $first;
            }
            $code .= "\n;";
        }
        $with = self::returning($code);
        if ($with === null) return $code;
        try {
            token_get_all($with, TOKEN_PARSE);
        } catch (\ParseError $e) {
            return $code;
        }
        self::$shows = true;
        return $with;
    }

    /** finish takes what the pad gave back: PHP says 1 when that is nothing */
    public static function finish($result): void
    {
        while (ob_get_level() > 0 && ob_end_flush());
        if (self::$shows || $result !== 1) self::value($result);
        self::$finished = true;
    }

    private static function returning(string $code): ?string
    {
        $statements = []; // each: first token, second token, start, end
        $now = null;
        $depth = $at = 0;
        $blockEnded = false;
        foreach (token_get_all($code) as $t) {
            [$id, $s] = is_array($t) ? $t : [$t, $t];
            $from = $at;
            $at += strlen($s);
            if (in_array($id, [T_WHITESPACE, T_COMMENT, T_DOC_COMMENT, T_OPEN_TAG], true)) continue;
            if ($id === T_CLOSE_TAG) $id = ';';
            if ($blockEnded) {
                $blockEnded = false;
                $more = in_array($id, self::GOES_ON, true) || ($id === T_WHILE && $now['first'] === T_DO);
                if (!$more) {
                    $statements[] = $now;
                    $now = null;
                }
            }
            if ($id === ';' && $depth === 0) {
                if ($now) $statements[] = $now;
                $now = null;
                continue;
            }
            if (!$now) $now = ['first' => $id, 'text' => strtolower($s), 'second' => null, 'start' => $from, 'end' => $at];
            elseif ($now['second'] === null) $now['second'] = $id;
            $now['end'] = $at;
            if (in_array($id, ['(', '[', '{', T_CURLY_OPEN, T_DOLLAR_OPEN_CURLY_BRACES], true) || (defined('T_ATTRIBUTE') && $id === T_ATTRIBUTE)) $depth++;
            if (in_array($id, [')', ']', '}'], true)) {
                $depth--;
                if ($id === '}' && $depth === 0 && self::isBlock($now)) $blockEnded = true;
            }
        }
        if ($now) $statements[] = $now;
        foreach ($statements as $s) if ($s['first'] === T_RETURN) self::$shows = true;
        $last = end($statements);
        if (!$last || in_array($last['first'], self::PLAIN, true) || self::isBlock($last)) return null;
        if ($last['first'] === T_STATIC && !in_array($last['second'], [T_FUNCTION, T_DOUBLE_COLON, defined('T_FN') ? T_FN : -1], true)) return null;
        if (in_array($last['text'], ['dump', 'dd', 'var_dump', 'print_r', 'print', 'printf', 'exit', 'die'], true)) return null;
        return substr($code, 0, $last['start']) . 'return (' . substr($code, $last['start'], $last['end'] - $last['start']) . ')' . substr($code, $last['end']);
    }

    private static function isBlock(array $s): bool
    {
        if ($s['first'] === '{' || in_array($s['first'], self::BLOCKS, true)) return true;
        if ($s['first'] === T_FUNCTION) return $s['second'] === T_STRING;
        return in_array($s['text'], ['enum', 'readonly'], true) && $s['second'] !== '(' && $s['second'] !== T_DOUBLE_COLON;
    }

    // ---------- projects ----------

    public static function boot(): void
    {
        $autoload = self::$root . '/vendor/autoload.php';
        if (self::$root !== '' && is_file($autoload)) require_once $autoload;
        elseif (self::$kind === 'laravel') throw new \RuntimeException("This project's packages aren't installed. Run `composer install` in it first.");
        if (self::$kind === 'laravel') {
            $app = require self::$root . '/bootstrap/app.php';
            $app->make(\Illuminate\Contracts\Console\Kernel::class)->bootstrap();
            self::queries($app);
            self::shortNames();
        }
        if (class_exists(\Symfony\Component\VarDumper\VarDumper::class)) {
            \Symfony\Component\VarDumper\VarDumper::setHandler(function ($v, $label = null) { self::dumped($v, $label === null ? null : (string) $label); });
        } elseif (!function_exists('dump') && !function_exists('dd')) {
            require __DIR__ . '/dump.php';
        }
    }

    public static function dumped($v, ?string $label = null): void
    {
        $line = null;
        foreach (debug_backtrace(DEBUG_BACKTRACE_IGNORE_ARGS) as $t) {
            if ($t['function'] === 'dd') self::send(['t' => 'dd']);
            if (($t['file'] ?? '') === self::$pad) {
                $line = $t['line'];
                break;
            }
        }
        self::value($v, $label ?? 'dump', $line);
    }

    private static function queries($app): void
    {
        if (!$app->bound('events')) return;
        $app['events']->listen(\Illuminate\Database\Events\QueryExecuted::class, function ($q) {
            $with = [];
            foreach (array_slice($q->bindings, 0, 200) as $b) {
                $with[] = $b instanceof \DateTimeInterface ? $b->format('Y-m-d H:i:s') : (is_scalar($b) || $b === null ? self::text((string) json_encode($b, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_INVALID_UTF8_SUBSTITUTE), 'obj')['v'] : gettype($b));
            }
            self::send(['t' => 'query', 'sql' => self::text($q->sql, 'obj')['v'], 'with' => $with, 'ms' => round((float) $q->time, 2), 'on' => $q->connectionName]);
        });
    }

    /** User means App\Models\User, unless the pad says otherwise */
    private static function shortNames(): void
    {
        $composer = json_decode((string) @file_get_contents(self::$root . '/composer.json'), true) ?: [];
        $spaces = array_keys($composer['autoload']['psr-4'] ?? []);
        $map = null;
        spl_autoload_register(function (string $name) use ($spaces, &$map) {
            if (strpos($name, '\\') !== false) return;
            foreach ($spaces as $space) {
                foreach (['Models\\', ''] as $in) {
                    if (class_exists($space . $in . $name) || interface_exists($space . $in . $name)) {
                        class_alias($space . $in . $name, $name);
                        return;
                    }
                }
            }
            if ($map === null) {
                $map = [];
                $file = self::$root . '/vendor/composer/autoload_classmap.php';
                foreach (is_file($file) ? require $file : [] as $class => $path) {
                    if (strpos(str_replace('\\', '/', $path), '/vendor/') !== false) continue;
                    $map[substr((string) strrchr('\\' . $class, '\\'), 1)] = $class;
                }
            }
            if (isset($map[$name]) && class_exists($map[$name])) class_alias($map[$name], $name);
        });
    }
}

[, Tinkpad::$pad, Tinkpad::$mark, Tinkpad::$root, Tinkpad::$kind] = $argv;
$argv = $_SERVER['argv'] = ['pad.php'];
$argc = $_SERVER['argc'] = 1;
ini_set('display_errors', '0');
ini_set('log_errors', '0');
ini_set('html_errors', '0');
error_reporting(E_ALL);
set_error_handler([Tinkpad::class, 'problem']);
register_shutdown_function([Tinkpad::class, 'last']);
try {
    file_put_contents(Tinkpad::$pad, Tinkpad::prepare(file_get_contents(Tinkpad::$pad)));
    Tinkpad::$booting = true;
    Tinkpad::boot();
    Tinkpad::$booting = false;
    Tinkpad::finish(require Tinkpad::$pad);
} catch (\Throwable $__tinkpad_error) {
    while (ob_get_level() > 0 && ob_end_flush());
    Tinkpad::error($__tinkpad_error);
    Tinkpad::$finished = true;
    exit(1);
}
