CREATE TABLE `items` (
  `code` TEXT NOT NULL,
  `name` TEXT NOT NULL,
  `price` INTEGER NOT NULL,
  `left` INTEGER NOT NULL,
  PRIMARY KEY (`code`)
) STRICT;
CREATE TABLE `orders` (
  `id` TEXT NOT NULL,
  `item` TEXT NOT NULL,
  `count` INTEGER NOT NULL,
  `total` INTEGER NOT NULL,
  `created_at` TEXT NOT NULL,
  CONSTRAINT `orders_item_fkey` FOREIGN KEY (`item`) REFERENCES `items` (`code`),
  PRIMARY KEY (`id`)
) STRICT;
CREATE INDEX `orders_item_idx` ON `orders` (`item`);
CREATE INDEX `orders_created_at_idx` ON `orders` (`created_at`);
