import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location("mcp_routes", Path(__file__).resolve().parents[1] / "macos/mcp-routes.py")
routes = importlib.util.module_from_spec(spec)
spec.loader.exec_module(routes)


class RouteTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.path = Path(self.temp.name) / "private.json"
        self.original = {"hostname": "my-work", "proxyHosts": ["internal.example"], "sites": [{"title": "Keep", "url": "https://internal.example"}]}
        self.path.write_text(json.dumps(self.original))

    def test_add_repeat_and_remove_preserve_existing_fields(self):
        routes.edit(self.path, "add", "one", "https://example.com/mcp")
        routes.edit(self.path, "add", "two", "https://second.example/mcp")
        routes.edit(self.path, "add", "one", "https://example.com/mcp")
        data = json.loads(self.path.read_text())
        self.assertEqual(data["mcpRoutes"], {"one": "https://example.com/mcp", "two": "https://second.example/mcp"})
        self.assertEqual({k: v for k, v in data.items() if k != "mcpRoutes"}, self.original)
        self.assertEqual(self.path.stat().st_mode & 0o777, 0o600)
        routes.edit(self.path, "remove", "one")
        self.assertEqual(json.loads(self.path.read_text())["mcpRoutes"], {"two": "https://second.example/mcp"})

    def test_different_target_requires_explicit_removal(self):
        routes.edit(self.path, "add", "one", "https://example.com/mcp")
        original = self.path.read_bytes()
        with self.assertRaises(ValueError):
            routes.edit(self.path, "add", "one", "https://other.example/mcp")
        self.assertEqual(self.path.read_bytes(), original)

    def test_symlink_is_preserved(self):
        link = self.path.with_name("link.json")
        link.symlink_to(self.path)
        routes.edit(link, "add", "one", "https://example.com/mcp")
        self.assertTrue(link.is_symlink())
        self.assertIn("one", json.loads(self.path.read_text())["mcpRoutes"])

    def test_invalid_targets_do_not_modify_configuration(self):
        original = self.path.read_bytes()
        for target in ["http://example.com/mcp", "https://u:p@example.com/mcp", "https://example.com/mcp#fragment", "https://localhost/mcp", "https://127.0.0.1/mcp", "https://[::1]/mcp", "https://example.com:99999/mcp"]:
            with self.assertRaises(ValueError):
                routes.edit(self.path, "add", "one", target)
            self.assertEqual(self.path.read_bytes(), original)

    def test_invalid_names_and_json_do_not_modify_configuration(self):
        for name in ["../one", "one/two", "UPPER", "", "x" * 65]:
            with self.assertRaises(ValueError):
                routes.edit(self.path, "add", name, "https://example.com/mcp")
        self.path.write_text('{invalid')
        with self.assertRaises(ValueError):
            routes.edit(self.path, "add", "one", "https://example.com/mcp")
        self.assertEqual(self.path.read_text(), '{invalid')


if __name__ == "__main__":
    unittest.main()
