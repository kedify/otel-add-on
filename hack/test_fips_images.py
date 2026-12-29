"""Select only the hardened OTel release digests for signing."""

import json
import subprocess
import unittest
from pathlib import Path


IMAGE = "ghcr.io/kedify/otel-add-on:v0.1.9"
FILTER = Path(__file__).with_name("fips-images.jq")


def artifact(suffix, digit, kind="Published Docker Image"):
    return {"name": IMAGE + suffix, "type": kind, "extra": {"Digest": "sha256:" + digit * 64}}


def select(rows):
    return subprocess.run(
        ["jq", "-e", "--arg", "image", IMAGE, "-f", str(FILTER)],
        text=True, input=json.dumps(rows), capture_output=True,
    )


class FipsImageTests(unittest.TestCase):
    def setUp(self):
        self.rows = [
            artifact("", "1", "Docker Manifest"),
            artifact("-hardened", "2", "Docker Manifest"),
            artifact("-amd64-hardened", "3"),
            artifact("-arm64-hardened", "4"),
        ]

    def test_selects_exact_published_images_for_this_tag(self):
        result = select(self.rows + [
            artifact("-amd64", "5"), artifact("-arm64", "6"),
            artifact("-hardened", "7", "Docker Image"),
            artifact("1-hardened", "8", "Docker Manifest"),
        ])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(json.loads(result.stdout), {
            "standard": "sha256:" + "1" * 64, "manifest": "sha256:" + "2" * 64,
            "amd64": "sha256:" + "3" * 64, "arm64": "sha256:" + "4" * 64,
        })

    def test_rejects_missing_ambiguous_or_invalid_digests(self):
        for index, row in enumerate(self.rows):
            others = self.rows[:index] + self.rows[index + 1:]
            for rows in (others, self.rows + [row], others + [dict(row, extra={})],
                         others + [dict(row, extra={"Digest": "sha256:abc"})],
                         others + [dict(row, extra=others[0]["extra"])]):
                with self.subTest(image=row["name"], rows=rows):
                    self.assertNotEqual(select(rows).returncode, 0)
