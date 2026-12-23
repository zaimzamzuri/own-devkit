package stack

// What PHP reads before each page of a site that needs it, so that it works
// at whatever address it's opened: its own, a phone's on your Wi-Fi, a public
// link's, or its own again on another port.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// siteHeader tells PHP a project's own addresses when it's opened at a
// shared one.
const siteHeader = "X-OWN-DevKit-Site"

const phpFirst = `<?php
// Written by OWN DevKit each time the web server starts. PHP reads it before
// each page of a WordPress site, and of a project that's shared.
//
// - A visit that came over HTTPS (through a public link, say) is told as one.
// - Shared with a phone or by a public link, pages name the address they're
//   opened at, where they'd name the project's own one, NAME.localhost.
// - A WordPress site answers at any address, also when its database has
//   another: another port's, or a live site's whose copy this is. WordPress
//   alone would send the visitor there. The database stays as it is.
(static function () {
	if (($_SERVER['HTTP_X_FORWARDED_PROTO'] ?? '') === 'https') {
		$_SERVER['HTTPS'] = 'on';
	}
	$host = $_SERVER['HTTP_HOST'] ?? '';
	$own = $_SERVER['HTTP_X_OWN_DEVKIT_SITE'] ?? ''; // at a shared address: the project's own
	$root = $_SERVER['DOCUMENT_ROOT'] ?? '';
	$wp = is_file($root . '/wp-includes/version.php') || is_file($root . '/wp/wp-includes/version.php');
	if (!$wp && $own === '' || !preg_match('~^([a-z0-9.-]+|\[[0-9a-f:]+\])(:\d+)?$~iD', $host)) {
		return;
	}
	$_SERVER['SERVER_NAME'] = preg_replace('~:\d+$~D', '', $host);
	$here = (($_SERVER['HTTPS'] ?? '') === 'on' ? 'https://' : 'http://') . $host;
	$was = []; // the addresses that aren't this one: shop.localhost => http://shop.localhost

	// $was's addresses in a text => this one, also as JSON has them
	// (http:\/\/); // before a name, with no http, only where $any says so
	$change = static function ($text, $names, $to, $any) {
		if (!$names || !is_string($text)) {
			return $text;
		}
		$names = implode('|', array_map(static function ($n) { return preg_quote($n, '~'); }, $names));
		$new = preg_replace_callback('~' . ($any ? '(?:https?:)?' : 'https?:') . '(\\\\*/)\1(?:' . $names . ')(?![\w:-]|\.\w)~i', static function ($m) use ($to) {
			return str_replace('/', $m[1], $to);
		}, $text);
		return is_string($new) ? $new : $text;
	};
	$page = static function ($out) use ($wp, $here, &$was, $change) {
		$names = array_map('strval', array_keys($was));
		$type = 'text/html';
		foreach (headers_list() as $h) {
			if (stripos($h, 'Location:') === 0 && !headers_sent() && ($to = $change($h, $names, $here, true)) !== $h) {
				header($to);
			} elseif (stripos($h, 'Content-Type:') === 0) {
				$type = $h;
			} elseif (stripos($h, 'Content-Encoding:') === 0) {
				$type = 'packed';
			}
		}
		if ($out === '' || !preg_match('~text/|xml|json|script~i', $type) || defined('REST_REQUEST') || defined('XMLRPC_REQUEST')) {
			return $out;
		}
		if (!headers_sent()) {
			header_remove('Content-Length');
		}
		if ($wp && function_exists('is_admin') && is_admin()) {
			// WordPress's own screens show what's in the database as it is, to be
			// worked on; but what they load and link to is at this address
			return preg_replace_callback('~<(?:script|link|img|iframe|form|a)\b[^>]*>~i', static function ($m) use ($change, $names, $here) {
				return $change($m[0], $names, $here, true);
			}, $out) ?? $out;
		}
		return $change($out, $names, $here, true);
	};
	$begun = false;
	$begin = static function () use ($page, &$begun) {
		if (!$begun) {
			$begun = true;
			if (ob_get_level() === 1 && ob_get_length() === 0) { // PHP's own small buffer: this one is in its place
				ob_end_clean();
			}
			ob_start($page, 1 << 20);
		}
	};

	if (!$wp) {
		foreach (explode(',', $own) as $name) {
			$was[$name] = 'http://' . $name;
		}
		$begin();
		return;
	}
	$move = static function ($url) use ($here, &$was, $begin) {
		if (!is_string($url) || !preg_match('~^https?://([^/]+)~i', $url, $m) || strcasecmp($m[0], $here) === 0 || defined('MULTISITE') && MULTISITE) {
			return $url;
		}
		$was[strtolower($m[1])] = $m[0];
		$begin();
		return $here . substr($url, strlen($m[0]));
	};
	// what's written here (posts, uploads, settings) names the site's own
	// address, as the rest of its database does
	$back = static function ($v) use ($host, &$was, $change) {
		if (!$was) {
			return $v;
		}
		$one = static function (&$s) use ($host, &$was, $change) { $s = $change($s, [$host], reset($was), false); };
		is_array($v) ? array_walk_recursive($v, $one) : $one($v);
		return $v;
	};
	$guid = static function ($id) use (&$was, $back) {
		if ($was) {
			global $wpdb;
			$now = $wpdb->get_var($wpdb->prepare("SELECT guid FROM {$wpdb->posts} WHERE ID = %d", $id));
			if ($back($now) !== $now) {
				$wpdb->update($wpdb->posts, ['guid' => $back($now)], ['ID' => $id]);
			}
		}
	};
	$meta = static function ($done, $id, $key, $value, $more) use ($back) {
		$new = $done === null ? $back($value) : $value;
		$save = current_filter() === 'add_post_metadata' ? 'add_metadata' : 'update_metadata';
		return $new === $value ? $done : $save('post', $id, wp_slash($key), wp_slash($new), $more);
	};
	$hook = static function ($f, $takes = 1) {
		return [99 => [['function' => $f, 'accepted_args' => $takes]]];
	};
	$GLOBALS['wp_filter'] = [
		'option_home' => $hook($move), 'option_siteurl' => $hook($move),
		'wp_insert_post_data' => $hook($back), 'wp_insert_attachment_data' => $hook($back), 'save_post' => $hook($guid),
		'pre_update_option' => $hook($back), 'add_post_metadata' => $hook($meta, 5), 'update_post_metadata' => $hook($meta, 5),
	];
})();
`

var ownPrepend = regexp.MustCompile(`(?m)^[ \t]*(auto_prepend_file|open_basedir)[ \t]*=[ \t]*"?[^"\s;]`)

// needsFirst says that a site at root needs that file: WordPress, and what's
// shared. The others' pages begin with their own code, as a debugger, say,
// expects.
func needsFirst(root string, shared bool) bool {
	return shared || fileExists(filepath.Join(root, "wp-includes", "version.php")) || fileExists(filepath.Join(root, "wp", "wp-includes", "version.php"))
}

// phpFirstEnv has the PHP in dir read it for those sites: from a folder of
// settings by site (see writePHPFirst), as php.ini would, so a project's own
// .user.ini goes before it. Not when its php.ini names another one, or keeps
// PHP to certain folders.
func (s *Stack) phpFirstEnv(dir string) []string {
	if ownPrepend.MatchString(readFile(filepath.Join(dir, "php.ini"))) {
		return nil
	}
	return []string{"PHP_INI_SCAN_DIR=" + filepath.Join(s.DataDir("php"), "sites")}
}

// writePHPFirst writes both, before PHP starts. PHP knows a site by the
// name the web server gives it, which is its own at a shared address too.
func (s *Stack) writePHPFirst(sites []webSite) error {
	file := filepath.Join(s.DataDir("php"), "first.php")
	os.MkdirAll(filepath.Join(s.DataDir("php"), "sites"), 0o755)
	writeIfNew(file, phpFirst)
	var b strings.Builder
	b.WriteString("; Written by OWN DevKit each time the web server starts.\n")
	for _, w := range sites {
		if w.First {
			fmt.Fprintf(&b, "\n[HOST=%s]\nauto_prepend_file=\"%s\"\n", w.Host, filepath.ToSlash(file))
		}
	}
	return os.WriteFile(filepath.Join(s.DataDir("php"), "sites", "first.ini"), []byte(b.String()), 0o644)
}

// ownAddresses are a site's own: the name with its port, for HTTP and
// HTTPS, as siteHeader has them.
func ownAddresses(host string, port, https int) string {
	at := func(p, usual int) string {
		if p == usual {
			return host
		}
		return host + ":" + strconv.Itoa(p)
	}
	all := at(port, 80)
	if https > 0 && at(https, 443) != all {
		all += "," + at(https, 443)
	}
	return all
}
