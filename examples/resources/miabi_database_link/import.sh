# Logical database: application/instance/database, each by name or id
terraform import miabi_database_link.app web/pg/app

# Redis instance: application/instance
terraform import miabi_database_link.cache web/cache
