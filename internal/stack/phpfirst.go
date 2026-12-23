package stack

// What PHP reads before each page of a site that needs it, so that it works
// at whatever address it's opened: its own, a phone's on your Wi-Fi, a public
// link's, or its own again on another port.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
//   another: another port's, a folder's it was in before, or a live site's
//   whose copy this is. WordPress alone would send the visitor there. The
//   database stays as it is.
(static function () {
	if (($_SERVER['HTTP_X_FORWARDED_PROTO'] ?? '') === 'https') {
		$_SERVER['HTTPS'] = 'on';
	}
	$host = $_SERVER['HTTP_HOST'] ?? '';
	$own = $_SERVER['HTTP_X_OWN_DEVKIT_SITE'] ?? ''; // at a shared address: the project's own
	$root = rtrim(strtr($_SERVER['DOCUMENT_ROOT'] ?? '', '\\', '/'), '/');
	// WordPress: where its index.php is, '' or /blog, and its own files below
	// that, '' or the folder index.php names (/wp)
	$wp = null;
	$at = '';
	foreach (explode('/', rtrim('.' . strtr(dirname($_SERVER['SCRIPT_NAME'] ?? ''), '\\', '/'), '/')) as $i => $folder) {
		$at .= $i ? '/' . $folder : '';
		if (is_file("$root$at/wp-includes/version.php")) {
			$wp = $wp && $wp[0] . $wp[1] === $at ? $wp : [$at, ''];
		} elseif (is_file("$root$at/index.php") && preg_match('~[\'"][./]*([\w./-]+)/wp-blog-header\.php~', (string) file_get_contents("$root$at/index.php", false, null, 0, 4096), $m) && is_file("$root$at/$m[1]/wp-includes/version.php")) {
			$wp = [$at, '/' . $m[1]];
		}
	}
	if (!$wp && $own === '' || !preg_match('~^([a-z0-9.-]+|\[[0-9a-f:]+\])(:\d+)?$~iD', $host)) {
		return;
	}
	$_SERVER['SERVER_NAME'] = preg_replace('~:\d+$~D', '', $host);
	$here = (($_SERVER['HTTPS'] ?? '') === 'on' ? 'https://' : 'http://') . $host;
	$was = []; // the addresses that aren't this one, and what they are here: shop.localhost => http://192.168.1.5:8101
	$db = [];  // and back: 192.168.1.5:8101 => http://shop.localhost

	// $these addresses in a text => what they are now, also as JSON has them
	// (http:\/\/); // before a name, with no http, only where $any says so
	$change = static function ($text, $these, $any) {
		if (!$these || !is_string($text)) {
			return $text;
		}
		krsort($these, SORT_STRING); // localhost/shop before localhost
		$names = implode('|', array_map(static function ($n) use ($these) {
			// what's to be shop.localhost/blog now, and is already, stays
			$to = strtolower(substr($these[$n], strpos($these[$n], '//') + 2));
			$is = strpos($to, $n . '/') === 0 ? '(?!' . preg_quote(substr($to, strlen($n)), '~') . '(?![\w-]))' : '';
			return str_replace('/', '\g{1}', preg_quote($n, '~') . $is);
		}, array_keys($these)));
		$new = preg_replace_callback('~' . ($any ? '(?:https?:)?' : 'https?:') . '(\\\\*/)\g{1}(' . $names . ')(?![\w:-]|\.\w)~i', static function ($m) use ($these) {
			return str_replace('/', $m[1], $these[strtolower(str_replace($m[1], '/', $m[2]))]);
		}, $text);
		return is_string($new) ? $new : $text;
	};
	$page = static function ($out) use ($wp, &$was, $change) {
		$type = 'text/html';
		foreach (headers_list() as $h) {
			if (stripos($h, 'Location:') === 0 && !headers_sent() && ($to = $change($h, $was, true)) !== $h) {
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
			// worked on; but what they load and link to is at this address. (In a
			// script, the block editor has a post's text: only its tag, then.)
			return preg_replace_callback('~(<script\b[^>]*+>)([^<]*+(?:<(?!/script\b)[^<]*+)*+)|<(?:link|img|iframe|form|a)\b[^>]*+>~i', static function ($m) use ($change, &$was) {
				return isset($m[1]) ? $change($m[1], $was, true) . $m[2] : $change($m[0], $was, true);
			}, $out) ?? $out;
		}
		if (!$wp && strpos($out, 'snapshot') !== false) {
			// Livewire knows by a checksum what it sent a page: that stays
			$parts = preg_split('~(\bwire:snapshot="[^"]*+"|"snapshot":"(?:[^"\\\\]++|\\\\.)*+")~s', $out, -1, PREG_SPLIT_DELIM_CAPTURE) ?: [$out];
			foreach ($parts as $i => $part) {
				$parts[$i] = $i % 2 ? $part : $change($part, $was, true);
			}
			return implode('', $parts);
		}
		return $change($out, $was, true);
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

	foreach ($own === '' ? [] : explode(',', $own) as $n) {
		$was[$n] = $here;
	}
	if (!$wp) {
		$begin();
		return;
	}
	$is = ['home' => $here . $wp[0], 'siteurl' => $here . $wp[0] . $wp[1]];
	$has = []; // what the database, or wp-config.php, has
	$name = static function ($url) { return strtolower(preg_replace('~^(?:https?://)?([^/:]+).*$~i', '$1', $url)); };
	$mine = $name($own === '' ? $host : $own);
	$move = static function ($url, $which) use ($is, $name, $mine, $begin, &$has, &$was, &$db) {
		if (!is_string($url) || !preg_match('~^https?://[^/\s]~i', $url) || defined('MULTISITE') && MULTISITE) {
			return $url;
		}
		$has[$which] = $url;
		if (strcasecmp($url, $is[$which]) === 0) {
			return $url;
		}
		if ($which === 'home' && $name($url) !== $mine && preg_match('~(^|\.)localhost$|^127\.~', $name($url)) && get_option('siteurl') && $name($url) !== $name($has['siteurl'] ?? $url)) {
			return $url; // a front of its own on this computer (http://localhost:3000), and WordPress behind it
		}
		// http://localhost/shop/wp is http://shop.localhost/wp now: so
		// http://localhost/shop is http://shop.localhost
		$from = $url;
		$to = $is[$which];
		while (preg_match('~^https?://[^/]+.*(/[^/]+)$~i', $to, $m) && strcasecmp(substr($from, -strlen($m[1])), $m[1]) === 0 && substr_count($from, '/') > 2) {
			$from = substr($from, 0, -strlen($m[1]));
			$to = substr($to, 0, -strlen($m[1]));
		}
		$bare = static function ($u) { return strtolower(substr($u, strpos($u, '//') + 2)); };
		$was[$bare($from)] = $to;
		$db = $db ?: [$bare($to) => $from];
		// a page cache would keep the page as it is before it's changed here
		defined('DONOTCACHEPAGE') || define('DONOTCACHEPAGE', true);
		$begin();
		return $is[$which];
	};
	// what's written here (posts, uploads, settings) names the site's own
	// address, as the rest of its database does
	$back = static function ($v) use (&$db, $change) {
		$one = static function (&$s) use (&$one, &$db, $change) {
			$new = $change($s, $db, false);
			if ($new !== $s && preg_match('~^[aOs]:\d+:~', $s) && ($in = @unserialize($s, ['allowed_classes' => false])) !== false) {
				// packed by a plugin itself: with the length of each text in it
				is_array($in) ? array_walk_recursive($in, $one) : $one($in);
				$new = serialize($in);
			}
			$s = $new;
		};
		if ($db) {
			is_array($v) ? array_walk_recursive($v, $one) : $one($v);
		}
		return $v;
	};
	$guid = static function ($id) use (&$db, $back) {
		if ($db) {
			global $wpdb;
			$now = $wpdb->get_var($wpdb->prepare("SELECT guid FROM {$wpdb->posts} WHERE ID = %d", $id));
			if ($back($now) !== $now) {
				$wpdb->update($wpdb->posts, ['guid' => $back($now)], ['ID' => $id]);
			}
		}
	};
	$meta = static function ($done, $id, $key, $value, $more) use ($back) {
		$new = $done === null ? $back($value) : $value;
		if ($new === $value || !preg_match('~^(add|update)_(\w+)_metadata$~D', current_filter(), $m)) {
			return $done;
		}
		return ($m[1] === 'add' ? 'add_metadata' : 'update_metadata')($m[2], $id, wp_slash($key), wp_slash($new), $more);
	};
	$hook = static function ($f, $takes = 1) {
		return [99 => [['function' => $f, 'accepted_args' => $takes]]];
	};
	$GLOBALS['wp_filter'] = [
		'option_home' => $hook(static function ($url) use ($move) { return $move($url, 'home'); }),
		'option_siteurl' => $hook(static function ($url) use ($move) { return $move($url, 'siteurl'); }),
		'wp_insert_post_data' => $hook($back), 'wp_insert_attachment_data' => $hook($back), 'save_post' => $hook($guid),
		'pre_update_option' => $hook($back),
		// SEO tables and style files of a plugin's own would keep this address
		'Yoast\WP\SEO\should_index_indexables' => $hook(static function ($yes) use (&$was) { return $yes && !$was; }),
		'pre_option_elementor_css_print_method' => $hook(static function ($how) use (&$was) { return $was ? 'internal' : $how; }),
	];
	foreach (['post', 'term', 'user', 'comment'] as $of) {
		$GLOBALS['wp_filter']["add_{$of}_metadata"] = $GLOBALS['wp_filter']["update_{$of}_metadata"] = $hook($meta, 5);
	}
})();
`

var ownPrepend = regexp.MustCompile(`(?m)^[ \t]*(auto_prepend_file|open_basedir)[ \t]*=[ \t]*"?[^"\s;]`)

// needsFirst says that a site at root needs that file: WordPress, there or in
// a folder of it, and what's shared. The others' pages begin with their own
// code, as a debugger, say, expects.
func needsFirst(root string, shared bool) bool {
	wp := func(dir string) bool { return fileExists(filepath.Join(dir, "wp-includes", "version.php")) }
	if shared || wp(root) {
		return true
	}
	in, _ := os.ReadDir(root)
	return slices.ContainsFunc(in, func(e os.DirEntry) bool { return e.IsDir() && wp(filepath.Join(root, e.Name())) })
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
