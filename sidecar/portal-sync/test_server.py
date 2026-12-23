"""python3 -m unittest (needs no browser)."""

import unittest
from unittest import mock

import server


class SecretRequired(unittest.TestCase):
    def test_network_address_needs_a_secret(self):
        with mock.patch.object(server, "SHARED_SECRET", ""):
            self.assertTrue(server.needs_secret("0.0.0.0"))
            self.assertFalse(server.needs_secret("127.0.0.1"))
        with mock.patch.object(server, "SHARED_SECRET", "synthetic"):
            self.assertFalse(server.needs_secret("0.0.0.0"))

    def test_main_refuses_to_start(self):
        with mock.patch.object(server, "SHARED_SECRET", ""), mock.patch.object(server, "LISTEN_ADDR", "0.0.0.0:0"):
            with self.assertRaises(SystemExit):
                server.main()


if __name__ == "__main__":
    unittest.main()
