resource "miabi_stack" "guestbook" {
  name        = "guestbook"
  description = "Guestbook web app and its moderation worker"

  # Shared by every member; a member's own variable with the same key wins.
  env = {
    DATABASE_URL = "$${{ secrets.GUESTBOOK_DATABASE_URL }}"
    REDIS_URL    = "$${{ secrets.GUESTBOOK_REDIS_URL }}"
  }
}

resource "miabi_application" "web" {
  name     = "guestbook"
  image    = "miabi/guestbook"
  tag      = "3.4.0"
  stack_id = miabi_stack.guestbook.id

  port {
    container_port = 8080
  }
}
